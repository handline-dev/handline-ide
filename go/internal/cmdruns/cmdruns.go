// Package cmdruns keeps the runs of a message's or an agent reply's command blocks (shell.open with a command and a block): one row of the meta table per block, so
// no migration. A run starts "running"; Settle ends it from what the terminal host says of its window.
package cmdruns

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/secrets"
)

const prefix = "run:"

// keep is how long a run row stays after it ends.
const keep = 30 * 24 * 3600

var blockRE = regexp.MustCompile(`^([rp]?)([0-9]{1,18}):([0-9]{1,9})$`)

// Owner is what a block belongs to: a chat message, an agent's reply item, or a run proposal (hl propose run), which has one block, 0.
type Owner byte

const (
	ByMessage  Owner = 0
	ByReply    Owner = 'r'
	ByProposal Owner = 'p'
)

// Block is a parsed "<message id>:<n>", "r<item id>:<n>" for the nth block of an agent's reply item, or "p<proposal id>:0" for a run
// proposal's command; Message is the message's, item's or proposal's id.
type Block struct {
	Message, N int64
	Owner      Owner
}

// ProposalBlock is the block of run proposal id's command.
func ProposalBlock(id int64) Block { return Block{Message: id, Owner: ByProposal} }

// ParseBlock reads a block's text; ok is false for any other text.
func ParseBlock(s string) (Block, bool) {
	m := blockRE.FindStringSubmatch(s)
	if m == nil {
		return Block{}, false
	}
	msg, _ := strconv.ParseInt(m[2], 10, 64)
	n, _ := strconv.ParseInt(m[3], 10, 64)
	b := Block{Message: msg, N: n}
	if m[1] != "" {
		b.Owner = Owner(m[1][0])
	}
	return b, true
}

func (b Block) String() string { return b.owner() + ":" + strconv.FormatInt(b.N, 10) }

// owner is the message id, or r or p and the reply item's or proposal's id.
func (b Block) owner() string {
	id := strconv.FormatInt(b.Message, 10)
	if b.Owner != ByMessage {
		return string(rune(b.Owner)) + id
	}
	return id
}

// Run is one run as kept: State is running, done, failed or stopped; Exit is set once it is done or failed. Agent is the agent whose chat
// it ran from, the one told how it ended; a row kept before it was recorded has none.
type Run struct {
	Block    string `json:"block"`
	Terminal string `json:"terminal"`
	Agent    string `json:"agent,omitempty"`
	Command  string `json:"command,omitempty"`
	Started  int64  `json:"started"`
	Ended    int64  `json:"ended,omitempty"`
	State    string `json:"state"`
	Exit     *int   `json:"exit,omitempty"`
	// Output is a founder's command's (bang.go) or a run proposal's: its window's last rows once it ended. Carried is a founder's command's:
	// the message that carries its end.
	Output  string `json:"output,omitempty"`
	Carried int64  `json:"carried,omitempty"`
	// Secrets is the file of each secret a run proposal's command was given, by name: its values are masked in what is told and kept.
	Secrets map[string]string `json:"secrets,omitempty"`
	// Device is the device row of the runner the window opened on, "" for this machine. RemovedDevice is the name that device had when
	// its removal stopped the run, "" when not kept.
	Device        string  `json:"device,omitempty"`
	RemovedDevice *string `json:"removed_device,omitempty"`
}

// Tag is what the window carries to tell it from a later pane with the same id.
func (r Run) Tag() string { return r.Block + "@" + strconv.FormatInt(r.Started, 10) }

// Seconds is how long it ran; -1 while it has not ended or when it ended unread.
func (r Run) Seconds() int64 {
	if r.Exit == nil {
		return -1
	}
	return max(r.Ended-r.Started, 0)
}

// StartWith records agent's run of command for block in terminal, replacing the one the block had, with the secrets in files (name to
// file, secrets.RunFiles).
func StartWith(q db.Q, b Block, terminal, agent, command string, started int64, files map[string]string) (Run, error) {
	return StartOn(q, b, terminal, agent, command, started, files, "")
}

// StartOn is StartWith for a window on the runner whose device row is device: the run ends if that device is removed.
func StartOn(q db.Q, b Block, terminal, agent, command string, started int64, files map[string]string, device string) (Run, error) {
	r := Run{Block: b.String(), Terminal: terminal, Agent: agent, Command: command, Started: started, State: "running", Secrets: files, Device: device}
	enc, _ := json.Marshal(r)
	return r, db.SetMetaAt(q, prefix+r.Block, string(enc), started)
}

func decode(name, value string) (Run, bool) {
	var r Run
	if json.Unmarshal([]byte(value), &r) != nil || r.Block != strings.TrimPrefix(name, prefix) {
		return Run{}, false
	}
	return r, true
}

// read is the kept runs whose key starts with from, read by the key's index as a range (a LIKE scans the whole table).
func read(q db.Q, from string) ([]Run, error) {
	to := from[:len(from)-1] + string(from[len(from)-1]+1)
	rows, err := q.Query("SELECT name, COALESCE(value, '') FROM meta WHERE name >= ? AND name < ? ORDER BY name", from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		if r, ok := decode(name, value); ok {
			out = append(out, r)
		}
	}
	return out, rows.Err()
}

// All is every kept run.
func All(q db.Q) ([]Run, error) { return read(q, prefix) }

// OfMessages is Of for each of messages ids that has runs, in one statement: every kept run is read by the key's index (few are kept,
// and only for keep), where a LIKE per message scans the table.
func OfMessages(q db.Q, ids []int64) (map[int64][]Run, error) {
	out := map[int64][]Run{}
	if len(ids) == 0 {
		return out, nil
	}
	want := map[int64]bool{}
	for _, id := range ids {
		want[id] = true
	}
	rows, err := q.Query("SELECT name, COALESCE(value, '') FROM meta WHERE name >= ? AND name < ? ORDER BY name", prefix, "run;")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name, value string
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		id, _, _ := strings.Cut(strings.TrimPrefix(name, prefix), ":")
		n, err := strconv.ParseInt(id, 10, 64)
		if r, ok := decode(name, value); ok && err == nil && want[n] {
			out[n] = append(out[n], r)
		}
	}
	for _, runs := range out {
		sort.SliceStable(runs, func(i, j int) bool { return runs[i].Started < runs[j].Started })
	}
	return out, rows.Err()
}

// OfReply is the runs of reply item id, oldest start first.
func OfReply(q db.Q, id int64) ([]Run, error) { return OfBlocks(q, Block{Message: id, Owner: ByReply}) }

// OfProposalRun is the run of run proposal id's command; ok is false while it has none.
func OfProposalRun(q db.Q, id int64) (Run, bool, error) {
	runs, err := OfBlocks(q, ProposalBlock(id))
	if err != nil || len(runs) == 0 {
		return Run{}, false, err
	}
	return runs[len(runs)-1], true, nil
}

// OfBlocks is the runs of every block of b's message or reply item, oldest start first.
func OfBlocks(q db.Q, b Block) ([]Run, error) {
	out, err := read(q, prefix+b.owner()+":")
	sort.SliceStable(out, func(i, j int) bool { return out[i].Started < out[j].Started })
	return out, err
}

// Replies is the runs of every reply item that has one, by item id, each oldest start first.
func Replies(q db.Q) (map[int64][]Run, error) {
	all, err := read(q, prefix+"r")
	out := map[int64][]Run{}
	for _, r := range all {
		if b, ok := ParseBlock(r.Block); ok { // the range has kept only reply blocks
			out[b.Message] = append(out[b.Message], r)
		}
	}
	for _, runs := range out {
		sort.SliceStable(runs, func(i, j int) bool { return runs[i].Started < runs[j].Started })
	}
	return out, err
}

// Settle ends every running run the host's answer shows over: its window is dead (exit status and end time are tmux's own), or gone, or
// is another pane now (stopped). The host is asked after the rows are read: StartRun opens a run's window before writing its row. An
// answer of nil is "could not ask": nothing ends; nor does a run on a machine answered says did not answer (nil: every one did). Rows that
// ended long ago are dropped. The write ended returns for each run it ends
// stands or falls with that end; a run started again since it was read is left alone.
func Settle(d *sql.DB, host func() (panes map[string]term.PaneRun, answered func(handle string) bool), now int64, ended Ended) error {
	runs, err := All(d)
	if err != nil {
		return err
	}
	if err := db.PruneRemovedDevices(d, now-keep); err != nil {
		return err
	}
	var panes map[string]term.PaneRun
	var answered func(string) bool
	if slices.ContainsFunc(runs, func(r Run) bool { return r.State == "running" }) {
		panes, answered = host()
	}
	for _, r := range runs {
		if r.State != "running" {
			if r.Ended > 0 && now-r.Ended > keep {
				if err := db.ClearMeta(d, prefix+r.Block); err != nil {
					return err
				}
			}
			continue
		}
		if r.Device != "" { // its device was removed: a rejoined node is another device
			gone, name, err := db.DeviceRemoval(d, r.Device)
			if err != nil {
				return err
			}
			if gone {
				r.State, r.Ended, r.RemovedDevice = "stopped", now, &name
				if err := end(d, r, now, ended); err != nil {
					return err
				}
				continue
			}
		}
		if panes == nil || answered != nil && !answered(r.Terminal) {
			continue
		}
		p, here := panes[r.Terminal]
		switch {
		case !here || p.Tag != r.Tag():
			r.State, r.Ended = "stopped", now
		case p.Dead:
			r = over(r, p, now)
		default:
			continue
		}
		if err := end(d, r, now, ended); err != nil {
			return err
		}
	}
	return nil
}

// over is r ended by its dead window p: tmux's exit status and end time.
func over(r Run, p term.PaneRun, now int64) Run {
	st := p.Status
	r.Exit, r.Ended = &st, p.DeadTime
	if r.Ended == 0 {
		r.Ended = now
	}
	r.State = "done"
	if st != 0 {
		r.State = "failed"
	}
	return r
}

// Replaced ends running run r before its window p is closed for a rerun: a command that has ended is told as Settle tells it, and one
// still running is stopped by the rerun the agent or the person asked for, untold.
func Replaced(d *sql.DB, r Run, p term.PaneRun, now int64, ended Ended) error {
	if p.Dead {
		return end(d, over(r, p, now), now, ended)
	}
	r.State, r.Ended = "stopped", now
	return end(d, r, now, nil)
}

// Ended is the hook run at a run's end, before the store's write lock is taken: the write it returns runs in the transaction that ends r, and
// what it sets on r is kept.
type Ended func(r *Run) func(db.Q) error

// Telling is the ended hook that tells a run's agent how it ended, with the last rows tail reads of its window; tail nil reads none. A
// founder's command is not told: it keeps its rows, and his next message carries its end (Carry). A run proposal is told and keeps its
// rows too, for the founder who ran it. The values of the secrets the command was given are masked in both (secrets.Masked).
func Telling(tail func(handle string, rows int) []string) Ended {
	return func(r *Run) func(db.Q) error {
		var rows []string
		if r.Agent != "" && r.Exit != nil && tail != nil {
			rows = secrets.Masked(tail(r.Terminal, OutputRows), r.Secrets, r.Started)
		}
		return func(tx db.Q) error {
			who, err := commandBy(tx, *r)
			if err != nil {
				return err
			}
			// a run stopped has no rows here: what its window showed was kept as it was closed (KeepOutput), and stays
			if b, ok := ParseBlock(r.Block); r.Exit != nil && (who != "" || ok && b.Owner == ByProposal) {
				r.Output = kept(rows)
			}
			if who != "" {
				return nil
			}
			return Tell(tx, *r, rows[max(len(rows)-TailRows, 0):])
		}
	}
}

// KeepOutput keeps the last rows of running run r's window on its row, masked, before the window is closed on purpose: a run stopped has
// no exit status and its window is gone, so what it had shown is kept now or lost. A run that ended meanwhile is left as it is.
func KeepOutput(d *sql.DB, r Run, rows []string, now int64) error {
	r.Output = kept(secrets.Masked(rows, r.Secrets, r.Started))
	enc, _ := json.Marshal(r)
	_, err := replaceRunning(d, r, enc, now)
	return err
}

// replaceRunning writes enc as r's row if the row is still the running run r was read as.
func replaceRunning(q db.Q, r Run, enc []byte, now int64) (bool, error) {
	return db.ReplaceMetaIfAt(q, now, prefix+r.Block, string(enc),
		db.KV{K: "state", V: "running"}, db.KV{K: "started", V: r.Started}, db.KV{K: "terminal", V: r.Terminal})
}

// end writes r's end, with what ended adds, if its row is still the running run r was read as. ended is called before Begin: the store
// takes the write lock at Begin, and ended may read the host (a window's last rows).
func end(d *sql.DB, r Run, now int64, ended Ended) error {
	var write func(db.Q) error
	if ended != nil {
		write = ended(&r)
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if write != nil {
		if err := write(tx); err != nil {
			return err
		}
	}
	enc, _ := json.Marshal(r)
	replaced, err := replaceRunning(tx, r, enc, now)
	if err != nil || !replaced {
		return err // started again since it was read (another window, maybe in the same second): that run is not over, and nothing is told
	}
	return tx.Commit()
}

// Now is the clock the daemon stamps a run with.
func Now() int64 { return time.Now().Unix() }
