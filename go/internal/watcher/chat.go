package watcher

import (
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/actor"
)

// The chat topic's cursors, kept in the database so a restart picks up where the last run left off.
const (
	chatTouched = "stream:chat_touched"
	chatEvents  = "stream:chat_events"
	chatPrompts = "stream:chat_prompts"
	chatStarts  = "stream:chat_sessions" // session starts
)

const chatTouchedNewest = "SELECT COALESCE(MAX(COALESCE(state_at, ts)), 0) FROM requests"

// Chat is the chat topic: a request of a chat that appeared or changed (chat.message), a prompt an agent opened or closed, a task event
// of a task it acts on and a conversation it began (chat.transcript), and an agent's working state (chat.working).
// Each is said once, to the chat of every agent it belongs to, and its data is what the chat reads return (reads.ChatRequest and the
// other builders). The first look says nothing, and neither does a restart: the requests touched in the second the cursor is at are
// taken as seen.
type Chat struct {
	Reads *reads.Env
	// Panes is what the terminal host says of the windows that run commands, and whether the machine a handle is on answered (nil:
	// every one did); nil, or nil from it, ends no run.
	Panes func() (map[string]term.PaneRun, func(handle string) bool)
	// Tail is the last rows of a run window, told to the run's agent when the run ends; nil tells no output.
	Tail func(handle string, rows int) []string
	// Log, when set, says why each run it ends as stopped was taken for gone: what the host listed of its window.
	Log         func(format string, args ...any)
	runSeen     map[string]string // run block -> the run as last said
	done        map[int64]string  // request -> the message as last said, for the ones touched in the second the cursor is at
	open        map[int64]bool    // the prompts told open and not yet told closed
	working     map[string]string
	running     bool                      // a command run was still running at the last look
	unbound     map[int64]bool            // the fresh session starts whose session id was not known at the last look
	bashSaid    map[int64]string          // the bash items of recent ! lines, as last said
	bashSettled map[int64]bool            // the recent ! lines that have landed with their output in
	bashOpen    bool                      // one of them was still waiting for its output at the last look
	toolsOn     map[string]map[int64]bool // agent -> its tool items running at the last look
	turning     map[string]bool           // the agents whose turn runs or that run work in the background, at the last look
	turnRuns    map[string]bool           // the agents whose turn runs, at the last look
	toolsAt     time.Time                 // when the tools pass last read
}

func (*Chat) Name() string { return "chat" }

// chatPass is one of Chat's passes: it runs when one of its tables moved (any of Chat's, with none of its own), while pending says so, or
// on a look that runs everything.
type chatPass struct {
	tables  []string
	pending func() bool // nil: never
	run     func(q *sql.DB, emit Emit) error
}

// passes are in their order: runs before requests, so the message a run said is then the one requests last saw; the working states before
// the tools, which read the agents whose turn runs.
func (c *Chat) passes() []chatPass {
	return []chatPass{
		{tables: []string{"meta", "requests", "events", "agents", "people", "operations", "comment_tells", "tasks", "task_requests", "task_comments",
			"task_turns"}, pending: func() bool { return c.running && c.Panes != nil }, run: c.runs},
		{tables: []string{"requests", "meta", "events", "agents", "people", "operations", "comment_tells", "tasks", "task_requests", "task_comments",
			"task_turns"}, run: c.requests},
		{tables: []string{"events", "tasks", "task_comments", "task_turns", "task_requests", "requests", "agents", "people"}, run: c.taskEvents},
		{tables: []string{"prompt_blocks"}, run: c.prompts},
		{tables: []string{"session_starts"}, run: c.sessions},
		{tables: []string{"requests"}, pending: func() bool { return c.bashOpen }, run: c.bash},
		{tables: []string{"agent_view"}, run: c.workingStates},
		// The tools reach no table: their pass runs on any move of the others (at most every toolsEvery) and while a call ran.
		{pending: func() bool { return len(c.toolsOn) > 0 }, run: func(_ *sql.DB, emit Emit) error { return c.tools(emit) }},
	}
}

func (c *Chat) Tables() []string {
	var out []string
	for _, p := range c.passes() {
		for _, t := range p.tables {
			if !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	slices.Sort(out)
	return out
}

// Pending is whether a pass has work no table announces: a command run still running at the last look while the terminal host is asked
// (its window ends without a write), a ! line waiting for its output, which reaches the transcript and no table, and an agent whose turn
// runs or a tool call that ran at the last look, whose result does too.
func (c *Chat) Pending() bool {
	for _, p := range c.passes() {
		if p.pending != nil && p.pending() {
			return true
		}
	}
	return false
}

func encoded(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func agentTarget(name string) map[string]any { return map[string]any{"screen": "agent", "id": name} }

func (c *Chat) say(emit Emit, typ, agent string, data any) error {
	_, err := emit(stream.Entry{Topic: "chat", Type: typ, Data: data, Agent: agent, Target: agentTarget(agent)})
	return err
}

func (c *Chat) Scan(q *sql.DB, emit Emit) error { return c.ScanMoved(q, emit, nil) }

// ScanMoved runs the passes a change reaches: those with a table moved says moved, and the pending ones; a nil moved runs them all.
func (c *Chat) ScanMoved(q *sql.DB, emit Emit, moved func(table string) bool) error {
	anyMoved := moved == nil || slices.ContainsFunc(c.Tables(), moved)
	for _, p := range c.passes() {
		reached := anyMoved
		if p.tables != nil && moved != nil {
			reached = slices.ContainsFunc(p.tables, moved)
		}
		if !reached && (p.pending == nil || !p.pending()) {
			continue
		}
		if err := p.run(q, emit); err != nil {
			return err
		}
	}
	return nil
}

// toolsEvery is how often the tools pass reads: while a call runs, the watcher looks every tick and a result reaches no table.
const toolsEvery = time.Second

// tools says each tool item that stopped running since the last look, of the agents whose turn runs or that run work in the background,
// and of those that had one running then. The first look says nothing.
func (c *Chat) tools(emit Emit) error {
	if time.Since(c.toolsAt) < toolsEvery {
		return nil
	}
	c.toolsAt = time.Now()
	first := c.toolsOn == nil
	on := map[string]map[int64]bool{}
	for agent := range c.turning {
		if err := c.toolsOf(emit, agent, on, first); err != nil {
			return err
		}
	}
	for agent := range c.toolsOn {
		if !c.turning[agent] {
			if err := c.toolsOf(emit, agent, on, first); err != nil {
				return err
			}
		}
	}
	c.toolsOn = on
	return nil
}

// toolsOf reads agent's tool items, says those told running at the last look that stopped, and keeps those running now in on.
func (c *Chat) toolsOf(emit Emit, agent string, on map[string]map[int64]bool, first bool) error {
	was := c.toolsOn[agent]
	from := int64(0)
	for id := range was {
		if from == 0 || id < from {
			from = id
		}
	}
	items, err := c.Reads.RecentTools(agent, c.turnRuns[agent], from)
	if err != nil {
		return err
	}
	for _, item := range items {
		id := item["id"].(int64)
		if item["running"] == true {
			if on[agent] == nil {
				on[agent] = map[int64]bool{}
			}
			on[agent][id] = true
		} else if was[id] && !first {
			if err := c.say(emit, "chat.transcript", agent, item); err != nil {
				return err
			}
		}
	}
	return nil
}

// bashWatch is how long after a ! line was sent its bash item is watched for; a read finds a later output.
const bashWatch = 15 * 60

// bash says the bash item of each ! line sent lately, when it appears and when its output comes. A line that has landed with its output in is
// settled, and its agent's transcript is not read again for it. The first look says nothing.
func (c *Chat) bash(q *sql.DB, emit Emit) error {
	since := db.Now() - bashWatch
	lines, err := reads.BashLines(q, since)
	if err != nil {
		return err
	}
	first := c.bashSaid == nil
	if first {
		c.bashSaid, c.bashSettled = map[int64]string{}, map[int64]bool{}
	}
	read := map[string]bool{}
	c.bashOpen = false
	for _, l := range lines {
		if !l.Landed || c.bashSettled[l.ID] || read[l.Agent] {
			continue
		}
		read[l.Agent] = true
		items, waiting, err := c.Reads.BashItems(l.Agent, since, 0)
		if err != nil {
			return err
		}
		c.bashOpen = c.bashOpen || len(waiting) > 0
		for _, item := range items {
			id, now := item["id"].(int64), encoded(item)
			if !first && c.bashSaid[id] != now {
				if err := c.say(emit, "chat.transcript", l.Agent, item); err != nil {
					return err
				}
			}
			c.bashSaid[id] = now
		}
		for _, other := range lines {
			if other.Agent == l.Agent && other.Landed && !slices.Contains(waiting, other.ID) {
				c.bashSettled[other.ID] = true
			}
		}
	}
	return nil
}

func (c *Chat) requests(q *sql.DB, emit Emit) error {
	last, err := Prime(q, chatTouched, chatTouchedNewest)
	if err != nil {
		return err
	}
	first := c.done == nil
	if first {
		c.done = map[int64]string{}
	}
	touched, err := requestsTouched(q, ChatTouchedSQL, sql.Named("last", last))
	if err != nil {
		return err
	}
	pass := c.Reads.ChatRequests()
	for _, t := range touched {
		req, err := pass.Get(t.id)
		if err != nil {
			return err
		}
		if req == nil {
			continue
		}
		message := encoded(req.Message)
		if c.done[t.id] == message {
			continue
		}
		if first && t.when.Int64 == last { // said before the restart: seen, not news
			c.done[t.id] = message
			continue
		}
		if err := c.tell(emit, req); err != nil {
			return err
		}
		if t.when.Int64 > last {
			last, c.done = t.when.Int64, map[int64]string{}
		}
		c.done[t.id] = message
		if err := db.SetCursor(q, chatTouched, last); err != nil {
			return err
		}
	}
	return nil
}

// tell says a message to the chats of its agents that list it, and its removal to one that does not once it is taken back. A chat that
// never held it drops the removal, so none is held back on a guess that it was never listed.
func (c *Chat) tell(emit Emit, req *reads.ChatRequest) error {
	var told []string
	for _, agent := range []string{req.Target, req.Requester} {
		if !reads.HasChat(agent) || slices.Contains(told, agent) {
			continue
		}
		told = append(told, agent)
		listed, err := c.Reads.ChatLists(req.ID, agent, "")
		if err != nil {
			return err
		}
		switch {
		case listed:
			err = c.say(emit, "chat.message", agent, req.Message)
		case reads.NeverReached(req.Message["state"]):
			err = c.say(emit, "chat.message_removed", agent, map[string]any{"id": req.ID})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// runs ends the runs their windows are done with, then says the message, or the reply item, of each run that started or changed. The first
// look says nothing.
func (c *Chat) runs(q *sql.DB, emit Emit) error {
	if c.Panes != nil {
		var panes map[string]term.PaneRun
		host := func() (map[string]term.PaneRun, func(string) bool) {
			var answered func(string) bool
			panes, answered = c.Panes()
			return panes, answered
		}
		tell := cmdruns.Telling(c.Tail)
		ended := func(r *cmdruns.Run) func(db.Q) error {
			if r.State == "stopped" && c.Log != nil {
				listed := make([]string, 0, len(panes))
				for h, p := range panes {
					listed = append(listed, h+"="+p.Tag)
				}
				slices.Sort(listed)
				c.Log("  run %s stopped: window %s, run tag %q; the host listed %v", r.Block, r.Terminal, r.Tag(), listed)
			}
			return tell(r)
		}
		if err := cmdruns.Settle(q, host, cmdruns.Now(), ended); err != nil {
			return err
		}
	}
	all, err := cmdruns.All(q)
	if err != nil {
		return err
	}
	first := c.runSeen == nil
	if first {
		c.runSeen = map[string]string{}
	}
	c.running = false
	for _, r := range all {
		c.running = c.running || r.State == "running"
	}
	pass := c.Reads.ChatRequests()
	for _, r := range all {
		now := encoded(r)
		before := c.runSeen[r.Block]
		c.runSeen[r.Block] = now
		block, _ := cmdruns.ParseBlock(r.Block)
		if first || before == now || block.Owner == cmdruns.ByProposal { // a proposal's run is told on the proposals topic
			continue
		}
		if block.Owner == cmdruns.ByReply {
			item, agent, ok, err := c.Reads.ReplyItem(block.Message)
			if err != nil {
				return err
			}
			if ok {
				if err := c.say(emit, "chat.transcript", agent, item); err != nil {
					return err
				}
			}
			continue
		}
		req, err := pass.Get(block.Message)
		if err != nil {
			return err
		}
		if req == nil {
			continue
		}
		if err := c.tell(emit, req); err != nil {
			return err
		}
		if c.done != nil {
			c.done[block.Message] = encoded(req.Message)
		}
	}
	return nil
}

func (c *Chat) taskEvents(q *sql.DB, emit Emit) error {
	seen, err := Prime(q, chatEvents, "SELECT COALESCE(MAX(id), 0) FROM events")
	if err != nil {
		return err
	}
	var top int64
	if err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events").Scan(&top); err != nil {
		return err
	}
	if top <= seen {
		return nil
	}
	kinds := reads.ChatTaskKinds()
	args := []any{seen, top}
	marks := ""
	for i, k := range kinds {
		if i > 0 {
			marks += ","
		}
		marks += "?"
		args = append(args, k)
	}
	// +kind: the rows after the cursor by id, not every row of each kind by the kind's index.
	ids, err := db.IDs(q, "SELECT id FROM events WHERE id > ? AND id <= ? AND +kind IN ("+marks+") ORDER BY id", args...)
	if err != nil {
		return err
	}
	for _, id := range ids {
		item, agent, ok, err := c.Reads.TaskEventItem(id)
		if err != nil {
			return err
		}
		if ok && agent != "" && !actor.IsPerson(agent) {
			if err := c.say(emit, "chat.transcript", agent, item); err != nil {
				return err
			}
		}
		if err := db.SetCursor(q, chatEvents, id); err != nil { // per row: an emit that fails does not repeat the ones before it
			return err
		}
	}
	return db.SetCursor(q, chatEvents, top) // past the rows of other kinds too, so the next look starts after them
}

func (c *Chat) prompts(q *sql.DB, emit Emit) error {
	shown, err := Prime(q, chatPrompts, "SELECT COALESCE(MAX(id), 0) FROM prompt_blocks")
	if err != nil {
		return err
	}
	if c.open == nil { // a prompt open before this daemon started is told closed when it closes
		c.open = map[int64]bool{}
		open, err := db.IDs(q, "SELECT id FROM prompt_blocks WHERE gone_at IS NULL AND id <= ?", shown)
		if err != nil {
			return err
		}
		for _, id := range open {
			c.open[id] = true
		}
	}
	fresh, err := db.IDs(q, "SELECT id FROM prompt_blocks WHERE id > ? ORDER BY id", shown)
	if err != nil {
		return err
	}
	for _, id := range fresh {
		item, agent, ok, err := c.Reads.PromptItem(id)
		if err != nil {
			return err
		}
		if ok {
			if err := c.say(emit, "chat.transcript", agent, item); err != nil {
				return err
			}
			if item["open"] == true {
				c.open[id] = true
			}
		}
		if err := db.SetCursor(q, chatPrompts, id); err != nil {
			return err
		}
	}
	held := make([]int64, 0, len(c.open))
	for id := range c.open {
		held = append(held, id)
	}
	slices.Sort(held)
	for _, id := range held {
		item, agent, ok, err := c.Reads.PromptItem(id)
		if err != nil {
			return err
		}
		if ok && item["open"] == true {
			continue
		}
		delete(c.open, id)
		if ok {
			if err := c.say(emit, "chat.transcript", agent, item); err != nil {
				return err
			}
		}
	}
	return nil
}

// sessions tells a session start once its session id is known: a structured start has it when it is written, a terminal launch when its
// first SessionStart hook binds it, within the bind window.
func (c *Chat) sessions(q *sql.DB, emit Emit) error {
	shown, err := Prime(q, chatStarts, "SELECT COALESCE(MAX(id), 0) FROM session_starts")
	if err != nil {
		return err
	}
	waiting, err := db.IDs(q, "SELECT id FROM session_starts WHERE resumed = 0 AND session_id IS NULL AND ts >= ?", db.Now()-db.BindWindowS)
	if err != nil {
		return err
	}
	now := map[int64]bool{}
	for _, id := range waiting {
		now[id] = true
	}
	var bound []int64
	for id := range c.unbound {
		if !now[id] {
			bound = append(bound, id)
		}
	}
	slices.Sort(bound)
	for _, id := range bound {
		if err := c.sayStart(emit, id); err != nil {
			return err
		}
	}
	c.unbound = now
	fresh, err := db.IDs(q, "SELECT id FROM session_starts WHERE id > ? ORDER BY id", shown)
	if err != nil {
		return err
	}
	for _, id := range fresh {
		if !now[id] { // one still unbound is told when it leaves c.unbound
			if err := c.sayStart(emit, id); err != nil {
				return err
			}
		}
		if err := db.SetCursor(q, chatStarts, id); err != nil {
			return err
		}
	}
	return nil
}

func (c *Chat) sayStart(emit Emit, id int64) error {
	item, agent, ok, err := c.Reads.SessionItem(id)
	if err != nil || !ok {
		return err
	}
	return c.say(emit, "chat.transcript", agent, item)
}

func (c *Chat) workingStates(q *sql.DB, emit Emit) error {
	rows, err := q.Query("SELECT agent, view FROM agent_view ORDER BY agent")
	if err != nil {
		return err
	}
	defer rows.Close()
	var names []string
	now, busy := map[string]map[string]any{}, map[string]bool{}
	for rows.Next() {
		var name, view string
		if err := rows.Scan(&name, &view); err != nil {
			return err
		}
		names = append(names, name)
		now[name] = reads.WorkingOf(view)
		busy[name] = reads.HasBackground(view)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	before := c.working
	c.working, c.turning, c.turnRuns = map[string]string{}, map[string]bool{}, map[string]bool{}
	for _, name := range names {
		c.working[name] = encoded(now[name])
		c.turnRuns[name] = now[name]["turn_running"] == true
		if c.turnRuns[name] || busy[name] {
			c.turning[name] = true
		}
	}
	if before == nil {
		return nil
	}
	for _, name := range names {
		if before[name] != c.working[name] {
			if err := c.say(emit, "chat.working", name, now[name]); err != nil {
				return err
			}
		}
	}
	return nil
}
