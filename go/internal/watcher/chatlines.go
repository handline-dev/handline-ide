package watcher

import (
	"context"
	"database/sql"
	"encoding/json"
	"hash/maphash"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/actor"
)

// linesEvery is how often ChatLines looks at what no table's count announces: new transcript rows, the calls that run and what holds back the
// messages not delivered yet.
const linesEvery = time.Second

const (
	newRows   = 2000          // the transcript rows one look takes
	linesKept = 200_000       // past this many, what was told is read again from the log, which keeps fewer
	openFor   = 3600          // a first look watches the calls made this many seconds before it
	waitedFor = 3 * 24 * 3600 // and the messages sent this many seconds before it and still settling
)

// ChatLines tells an open chat every line chat.page lists, as it lists it: chat.line for one that is new or reads otherwise than when last
// told, chat.line_removed for one it lists no more. A page read before with these applied is the page read again. What was told is kept, so a
// source may be looked at twice and a line told once; a restart reads it back from the log. The first look ever says nothing.
type ChatLines struct {
	Reads *reads.Env

	live    *reads.LiveChat
	said    map[lineKey]uint64        // each line's hash as last told, gone for one taken back
	quiet   bool                      // the first look ever, until it is through
	at      time.Time                 // when the look linesEvery paces was last taken
	moved   bool                      // a table moved since the waiting messages were last read
	waiting map[int64]string          // the messages still settling, each as it read when last told
	open    map[string]map[int64]bool // the calls still to end: agent -> transcript rows
	prompts map[int64]bool            // the open ones
	unbound map[int64]bool            // the session starts whose session id is not known
	runs    map[string]string         // run block -> the run as last told
	ending  map[int64]bool            // the messages and replies last told with a command running, until runs are first read
	settled map[int64]bool            // the landed ! lines with nothing more to come
	printed bool                      // no landed ! line still waits for its output
}

type lineKey struct {
	agent string
	item  bool
	id    int64
}

const (
	gone    = 0
	unasked = "\x00" // how a waiting message reads before it is first read: none reads so
)

var lineSeed = maphash.MakeSeed()

func hashOf(line []byte) uint64 { return maphash.Bytes(lineSeed, line) | 1 }

func (*ChatLines) Name() string { return "chat lines" }

// Spacing: each run recomputes the whole view (Spaced).
func (*ChatLines) Spacing() time.Duration { return HeavySpacing }

func (*ChatLines) Tables() []string {
	return []string{"actions", "agent_state", "agent_view", "agents", "comment_tells", "cursors", "events", "meta", "operations", "people", "prefs", "prompt_blocks",
		"requests", "session_starts", "task_blocks", "task_comments", "task_requests", "task_tags", "task_turns", "tasks", "workspaces"}
}

// Pending is true once every linesEvery.
func (c *ChatLines) Pending() bool { return time.Since(c.at) >= linesEvery }

func (c *ChatLines) Scan(q *sql.DB, emit Emit) error { return c.ScanMoved(q, emit, nil) }

func (c *ChatLines) ScanMoved(q *sql.DB, emit Emit, moved func(table string) bool) error {
	if c.live == nil || len(c.said) > linesKept {
		if err := c.start(q); err != nil {
			return err
		}
		moved = nil
	}
	reached := func(tables ...string) bool { return moved == nil || slices.ContainsFunc(tables, moved) }
	c.moved = c.moved || reached(c.Tables()...)
	paced := c.Pending()
	// The requests come first: they say where parts begin.
	for _, s := range []struct {
		look bool
		run  func(*sql.DB, Emit) error
	}{
		{reached("requests"), c.requests},
		{reached("events"), c.events},
		{paced, c.rows},
		{paced && c.moved, c.held},
		{reached("prompt_blocks"), c.blocks},
		{reached("session_starts"), c.starts},
		{reached("requests") || paced && !c.printed, c.bash},
		{reached("meta"), c.ran},
	} {
		if !s.look {
			continue
		}
		if err := s.run(q, emit); err != nil {
			return err
		}
	}
	if paced {
		c.at, c.moved = time.Now(), false
	}
	c.quiet = false
	return nil
}

// start reads what a look is compared with: the cursors, what was told, and the lines that may change with no row of their own.
func (c *ChatLines) start(q *sql.DB) error {
	_, told, err := db.CursorUpdated(q, reads.LinesRows)
	if err != nil {
		return err
	}
	for name, newest := range reads.LinesNewest {
		at, err := Prime(q, name, newest)
		if err != nil {
			return err
		}
		var top int64
		if err := q.QueryRowContext(context.Background(), string(newest)).Scan(&top); err != nil {
			return err
		}
		if top < at { // the board is a copy made anew, whose transcript rows are numbered again
			if err := db.SetCursor(q, name, top); err != nil {
				return err
			}
		}
	}
	touched, err := db.Cursor(q, reads.LinesTouched)
	if err != nil {
		return err
	}
	live, err := c.Reads.LiveChat(touched)
	if err != nil {
		return err
	}
	n := &ChatLines{Reads: c.Reads, live: live, quiet: !told || c.quiet, waiting: map[int64]string{}, open: map[string]map[int64]bool{}, prompts: map[int64]bool{}, ending: map[int64]bool{}, settled: map[int64]bool{}}
	if err := n.readSaid(); err != nil {
		return err
	}
	held, err := live.Settling(db.Now() - waitedFor)
	if err != nil {
		return err
	}
	for _, id := range held {
		n.waiting[id] = unasked
	}
	bound, err := live.StartsSince(db.Now() - db.BindWindowS)
	if err != nil {
		return err
	}
	n.unbound = setOf(bound)
	calls, err := live.CallsSince(db.Now() - openFor)
	if err != nil {
		return err
	}
	for _, r := range calls {
		n.watch(r.Agent, r.Seq)
	}
	*c = *n
	return nil
}

func setOf(ids []int64) map[int64]bool {
	out := make(map[int64]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

func (c *ChatLines) watch(agent string, seq int64) {
	if c.open[agent] == nil {
		c.open[agent] = map[int64]bool{}
	}
	c.open[agent][seq] = true
}

// toldLine is what of a told line says it is still to change.
type toldLine struct {
	ID            int64
	Running, Open bool
	Runs          []struct{ State string }
	To            string  // a message's
	DeliveredAt   *string `json:"delivered_at"`
	LandedAt      *string `json:"landed_at"`
}

func (l toldLine) settling() bool {
	return l.To != "" && (l.LandedAt == nil || l.DeliveredAt == nil && !actor.IsPerson(l.To))
}

func (l toldLine) unfinished() bool {
	return l.Running || l.Open || l.settling() || slices.ContainsFunc(l.Runs, func(r struct{ State string }) bool { return r.State == "running" })
}

// readSaid reads what was told from the log, and takes up again each line last told as running, open or settling: it may have ended while nothing looked.
func (c *ChatLines) readSaid() error {
	c.said = map[lineKey]uint64{}
	going := map[lineKey]toldLine{}
	err := c.live.Told(func(t reads.ToldLine) error {
		var d struct{ Message, Item json.RawMessage }
		if err := json.Unmarshal(t.Data, &d); err != nil {
			return err
		}
		key, line := lineKey{agent: t.Agent, item: d.Item != nil}, d.Message
		if key.item {
			line = d.Item
		}
		if t.Removed {
			err := json.Unmarshal(line, &key.id)
			c.said[key] = gone
			delete(going, key)
			return err
		}
		var told toldLine
		err := json.Unmarshal(line, &told)
		key.id = told.ID
		c.said[key] = hashOf(line)
		if delete(going, key); told.unfinished() {
			going[key] = told
		}
		return err
	})
	if err != nil {
		return err
	}
	for key, told := range going {
		switch {
		case told.Running:
			seq, err := c.live.CallOf(key.agent, key.id)
			if err != nil {
				return err
			}
			if seq != 0 {
				c.watch(key.agent, seq)
			}
		case told.Open:
			ids, err := c.live.PromptsOf(key.agent, key.id)
			if err != nil {
				return err
			}
			for _, id := range ids {
				c.prompts[id] = true
			}
		default:
			c.ending[key.id] = true // looked up by the runs there are, so one with none costs nothing
			if told.settling() {
				c.waiting[key.id] = unasked
			}
		}
	}
	return nil
}

// tell says each line that reads otherwise than when it was last told.
func (c *ChatLines) tell(emit Emit, lines ...reads.ChatLine) error {
	var news []reads.ChatLine
	var read [][]byte
	for _, l := range lines {
		was, told := c.said[keyOf(l)]
		if l.Line == nil {
			if told && was != gone || !told && l.Taken {
				news, read = append(news, l), append(read, nil)
			}
			continue
		}
		line, err := json.Marshal(l.Line)
		if err != nil {
			return err
		}
		if was != hashOf(line) {
			news, read = append(news, l), append(read, line)
		}
	}
	if len(news) == 0 {
		return nil
	}
	tasks := make([][]any, len(news))
	if !c.quiet {
		var err error
		if tasks, err = c.live.Tasks(news); err != nil {
			return err
		}
	}
	for i, l := range news {
		kind := "message"
		if l.Item {
			kind = "item"
		}
		typ, data, now := "chat.line_removed", map[string]any{kind: l.ID}, uint64(gone)
		if l.Line != nil {
			typ, data, now = "chat.line", map[string]any{kind: json.RawMessage(read[i])}, hashOf(read[i])
		}
		if was, told := c.said[keyOf(l)]; told && was == now {
			continue // twice in lines
		}
		if len(tasks[i]) > 0 {
			data["tasks"] = tasks[i]
		}
		if !c.quiet {
			if _, err := emit(stream.Entry{Topic: "chat", Type: typ, Data: data, Agent: l.Agent, Target: agentTarget(l.Agent)}); err != nil {
				return err
			}
		}
		c.said[keyOf(l)] = now
	}
	return nil
}

func keyOf(l reads.ChatLine) lineKey { return lineKey{l.Agent, l.Item, l.ID} }
