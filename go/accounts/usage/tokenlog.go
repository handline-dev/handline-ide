package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
)

// What each API call spent, per account, kept beside the percentages: one token_calls row per call, read from the conversation logs
// under the account's own .claude/projects, or a codex account's sessions - never anything else under the account directory. Nothing in
// the picking rules reads these rows.

const (
	// TokenRetentionDays: kept longer than the samples they are fitted against.
	TokenRetentionDays = 60
	// BackfillDays: a transcript untouched for longer than this is not scanned at all.
	BackfillDays = 14
	// BytesPerTick of transcript are read per account per tick, so the first run catches up a slice at a time.
	BytesPerTick = 4 * 1024 * 1024
	// MaxRecordBytes bounds the overspend on one record that does not fit the tick's budget; a longer one is passed over unread.
	MaxRecordBytes = 64 * 1024 * 1024

	offsetsMeta = "tokenoffsets:"
)

// Call is one transcript line that carries a call's usage.
type Call struct {
	Session string `json:"session"`
	Req     string `json:"req"`
	TS      int64  `json:"ts"`
	Model   string `json:"model"`
	Cwd     string `json:"cwd"`
	Side    int    `json:"side"`
	Tokens  Tokens `json:"tokens"`
}

// callTS is an ISO-8601 stamp with an offset, in unix seconds; one without an offset is not a time we can place.
func callTS(stamp string) (int64, bool) {
	t, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		return 0, false
	}
	return t.Unix(), true
}

// tokenCount is int(v or 0): absent or null is 0, a number truncates, anything else is not a count.
func tokenCount(v any) (int64, bool) {
	if v == nil {
		return 0, true
	}
	f, ok := num(v)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return int64(f), true
}

// ParseCall is the call a transcript line carries, ok false for any other line.
func ParseCall(line []byte) (Call, bool) {
	if !bytes.Contains(line, []byte(`"usage"`)) {
		return Call{}, false
	}
	var v any
	if decodeNumbers(line, &v) != nil {
		return Call{}, false
	}
	o, _ := v.(map[string]any)
	req := requestID(o["requestId"])
	if o == nil || o["type"] != "assistant" || req == "" {
		return Call{}, false
	}
	m, _ := o["message"].(map[string]any)
	u, isMap := m["usage"].(map[string]any)
	ts, tsOK := callTS(strOf(o["timestamp"]))
	model := strOf(m["model"])
	// A synthetic message (an error the client wrote) carries no usage of a call.
	if !isMap || !tsOK || model == "" || strings.HasPrefix(model, "<") {
		return Call{}, false
	}
	c := Call{Session: strOf(o["sessionId"]), Req: req, TS: ts, Model: model, Cwd: strOf(o["cwd"])}
	if truthy(o["isSidechain"]) {
		c.Side = 1
	}
	details, _ := u["output_tokens_details"].(map[string]any)
	for _, f := range []struct {
		dst *int64
		src any
	}{{&c.Tokens.Inp, u["input_tokens"]}, {&c.Tokens.CC, u["cache_creation_input_tokens"]}, {&c.Tokens.CR, u["cache_read_input_tokens"]},
		{&c.Tokens.Out, u["output_tokens"]}, {&c.Tokens.Thinking, details["thinking_tokens"]}} {
		n, ok := tokenCount(f.src)
		if !ok {
			return Call{}, false
		}
		*f.dst = n
	}
	if split, ok := u["cache_creation"].(map[string]any); ok {
		if n, ok := tokenCount(split["ephemeral_1h_input_tokens"]); ok {
			c.Tokens.CC1h = n
		}
	}
	return c, true
}

func strOf(v any) string {
	s, _ := v.(string)
	return s
}

// requestID is a call's requestId as text: a string as it is, a nonzero number in its digits, else "".
func requestID(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		if f, err := x.Float64(); err == nil && f != 0 {
			return x.String()
		}
	}
	return ""
}

// saveCalls files the calls. One request is written as several lines while it streams, the later ones with more output: the row keeps
// the largest of each. A response read again from another account's folder (an account move copies the conversation) keeps the account,
// agent and task it was first filed with. A call is charged by charge, from the time it was made; the first line that names an agent decides.
func saveCalls(q db.Q, acct, node string, calls []Call, charge func(session string, ts int64) (Charge, error)) error {
	for _, c := range calls {
		o, err := charge(c.Session, c.TS)
		if err != nil {
			return err
		}
		var task any
		if o.Task != 0 {
			task = o.Task
		}
		if _, err := q.Exec("INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node) "+
			"VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(session, req) DO UPDATE SET "+
			"out=MAX(out, excluded.out), thinking=MAX(thinking, excluded.thinking), "+
			"inp=MAX(inp, excluded.inp), cc=MAX(cc, excluded.cc), cr=MAX(cr, excluded.cr), cc1h=MAX(cc1h, excluded.cc1h), "+
			"task_id=CASE WHEN agent = '' THEN excluded.task_id ELSE task_id END, agent=CASE WHEN agent = '' THEN excluded.agent ELSE agent END, "+
			"node=CASE WHEN node = '' THEN excluded.node ELSE node END",
			acct, c.Session, c.Req, c.TS, c.Model, c.Cwd, c.Side,
			c.Tokens.Inp, c.Tokens.CC, c.Tokens.CR, c.Tokens.Out, c.Tokens.Thinking, c.Tokens.CC1h, o.Agent, task, node); err != nil {
			return err
		}
	}
	return nil
}

type transcript struct {
	key, path string
	mtime     int64
	done      int64
}

// IngestTokens reads what the account's transcripts gained since the last call, up to budget bytes, and record it.
// It answers the lines that parsed as a call, which is more than the rows written when one streamed over several. The read positions
// are kept in the board's meta.
func (e *Env) IngestTokens(q db.Q, acct string, budget int) (int, error) {
	raw, _, err := db.Meta(q, offsetsMeta+acct)
	if err != nil {
		return 0, err
	}
	var kept map[string]any
	if raw == "" || !decodeObject(raw, &kept) || kept == nil {
		kept = map[string]any{}
	}
	calls, moved, ok := e.NewCalls(acct, kept, budget)
	if !ok {
		return 0, nil
	}
	if err := e.SaveCalls(q, acct, joined.NodeIDOf(e.Home), calls); err != nil {
		return 0, err
	}
	b, err := json.Marshal(moved)
	if err != nil {
		return len(calls), err
	}
	return len(calls), db.SetMeta(q, offsetsMeta+acct, string(b))
}

// SaveCalls records calls as the account's, spent on the machine node, each charged to the agent and task whose session made it.
func (e *Env) SaveCalls(q db.Q, acct, node string, calls []Call) error {
	if len(calls) == 0 {
		return nil
	}
	ch, err := e.NewCharger(q)
	if err != nil {
		return err
	}
	return saveCalls(q, acct, node, calls, ch.At)
}

// NewCalls is what the account's transcripts gained since the read positions kept (by file, relative to its tree: a Claude account's
// projects, a codex account's sessions), up to budget bytes, and the positions after it; ok is false for an account with no transcripts
// here. It needs no board: a runner reads its own accounts with it and keeps the positions itself. A file is read from where it stopped,
// and only up to its last whole line. Only regular files are read: a link is not followed out of the tree. The position of a file that
// is gone is dropped, unless part of the tree could not be read.
func (e *Env) NewCalls(acct string, kept map[string]any, budget int) (calls []Call, moved map[string]any, ok bool) {
	sub, parse := "projects", claudeCalls
	switch team.AccountVendor(e.Home, acct) {
	case team.DefaultVendor:
	case "codex":
		sub, parse = "sessions", codexCalls
	default:
		return nil, kept, false
	}
	dir, err := team.AccountConfigDir(e.Home, acct)
	if err != nil {
		return nil, kept, false
	}
	root := filepath.Join(dir, sub)
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil, kept, false
	}
	moved = make(map[string]any, len(kept))
	maps.Copy(moved, kept)
	fresh := int64(e.now()) - BackfillDays*86400
	var todo []transcript
	seen, partial := map[string]bool{}, false
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			partial = true
			return nil
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		key, _ := filepath.Rel(root, p)
		info, err := d.Info()
		if err != nil {
			partial = true
			return nil
		}
		seen[key] = true
		var done int64
		if f, ok := num(moved[key]); ok {
			done = int64(f)
		}
		_, known := moved[key]
		if info.Size() > done && (known || info.ModTime().Unix() >= fresh) {
			todo = append(todo, transcript{key, p, info.ModTime().UnixNano(), done})
		}
		return nil
	})
	if !partial {
		for key := range moved {
			if !seen[key] {
				delete(moved, key)
			}
		}
	}
	sort.Slice(todo, func(i, j int) bool {
		if todo[i].mtime != todo[j].mtime {
			return todo[i].mtime > todo[j].mtime
		}
		return todo[i].key > todo[j].key
	})
	for _, t := range todo {
		if budget <= 0 {
			break
		}
		chunk, end, skip := readWhole(t.path, t.done, budget)
		if skip > 0 {
			budget -= skip
			moved[t.key] = t.done + int64(skip)
			continue
		}
		if end == 0 {
			continue
		}
		budget -= end
		calls = append(calls, parse(t.path, chunk[:end])...)
		moved[t.key] = t.done + int64(end)
	}
	return calls, moved, true
}

// claudeCalls are the calls whole lines of a Claude Code transcript carry.
func claudeCalls(_ string, lines []byte) []Call {
	var calls []Call
	for _, line := range bytes.Split(lines, []byte("\n")) {
		if c, ok := ParseCall(line); ok {
			calls = append(calls, c)
		}
	}
	return calls
}

// readWhole reads up to budget bytes of the file from off and answers them with the length of the whole lines among them. A record
// that does not fit the budget is read whole rather than stall the file forever, up to MaxRecordBytes; a longer one is passed over
// unread and skip is its length, so the next tick starts after it. A record the file ends inside is not whole yet.
func readWhole(path string, off int64, budget int) (chunk []byte, end, skip int) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, 0
	}
	defer f.Close()
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil, 0, 0
	}
	chunk, _ = io.ReadAll(io.LimitReader(f, int64(budget)))
	end = bytes.LastIndexByte(chunk, '\n') + 1
	if end > 0 || len(chunk) < budget {
		return chunk, end, 0
	}
	br := bufio.NewReaderSize(f, 64<<10)
	var rest []byte
	n, over := 0, false
	for {
		part, err := br.ReadSlice('\n')
		n += len(part)
		if !over {
			if len(chunk)+n > MaxRecordBytes {
				over, rest = true, nil
			} else {
				rest = append(rest, part...)
			}
		}
		if err == nil {
			break
		}
		if err != bufio.ErrBufferFull {
			return chunk, 0, 0
		}
	}
	if over {
		return nil, 0, len(chunk) + n
	}
	chunk = append(chunk, rest...)
	return chunk, len(chunk), 0
}

// PruneTokens deletes calls older than the retention window and report how many.
func (e *Env) PruneTokens(q db.Q) (int64, error) {
	return exec(q, "DELETE FROM token_calls WHERE ts < ?", int64(e.now())-TokenRetentionDays*86400)
}

// TokenTotals is the tokens of each class the account spent in (lo, hi].
func TokenTotals(q db.Q, account string, lo, hi int64) (Tokens, error) {
	var t Tokens
	err := q.QueryRow("SELECT COALESCE(SUM(inp),0), COALESCE(SUM(cc),0), COALESCE(SUM(cr),0), COALESCE(SUM(out),0), "+
		"COALESCE(SUM(thinking),0), COALESCE(SUM(cc1h),0) FROM token_calls WHERE account = ? AND ts > ? AND ts <= ?", account, lo, hi).
		Scan(&t.Inp, &t.CC, &t.CR, &t.Out, &t.Thinking, &t.CC1h)
	return t, err
}
