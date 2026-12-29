package reads

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/requestref"
)

// chatPage is chat.page: the newest parts of an agent's chat, or those before a cursor, each whole, with every line they hold.
func (e *Env) chatPage(c *rpc.Conn, params map[string]any) (any, error) {
	before, err := readPartCursor(params)
	if err != nil {
		return nil, err
	}
	limit, err := limitOr(params, maxLimit, pageParts)
	if err != nil {
		return nil, err
	}
	const agentRequired = true
	agent, err := e.chatAgent(params, agentRequired)
	if err != nil {
		return nil, err
	}
	if agent, err = e.viewSeat(c, agent); err != nil {
		return nil, err
	}
	ch := &chat{e: e, agent: isAgent(c), viewer: requestref.Viewer(c)}
	ps, lo, err := ch.pageBefore(agent, before, limit)
	if err != nil {
		return nil, err
	}
	more := lo > 0 || !ps.whole
	messages, items, working, err := ch.lines(ps, lo, ps.end-1)
	if err != nil {
		return nil, err
	}
	tasks, err := e.tasksNamed(c, messages, items)
	if err != nil {
		return nil, err
	}
	wrote, err := queryOne(e.DB, "SELECT MAX(ts) AS ts FROM requests WHERE requester = ? AND target = ? AND "+actor.PersonSQL("requester")+
		" AND NOT "+carriesTask+" AND "+reachedSQL, ch.viewer, agent)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"messages": messages, "items": items, "tasks": tasks, "from": nil, "before": nil, "more": more, "working": working,
		"wrote_at": ts(wrote["ts"])}
	if more {
		out["from"], out["before"] = ts(ps.at[lo].ts), ps.at[lo].cursor()
	}
	return out, nil
}

// lines are the messages and transcript items of parts lo to hi, each with its part, in the order of the parts and oldest first in each, and
// the agent's working line. One whose session the reader may not see has its messages alone.
func (c *chat) lines(ps *parts, lo, hi int) (messages, items []any, working map[string]any, err error) {
	ids := slices.Concat(ps.messages[lo : hi+1]...)
	found, err := query(c.e.DB, requestSelect+" WHERE id IN ("+sqltext.Marks(len(ids))+")", ids...)
	if err != nil {
		return nil, nil, nil, err
	}
	byID := map[int64]row{}
	for _, r := range found {
		byID[r.i("id")] = r
	}
	rs := make([]row, 0, len(ids))
	for _, id := range ids {
		if r := byID[id.(int64)]; r != nil {
			rs = append(rs, r)
		}
	}
	if messages, err = c.messagesOf(rs); err != nil {
		return nil, nil, nil, err
	}
	partOf := func(r row) int { return ps.ofMessage(r.i("ts"), r.i("id")) }
	for i, m := range messages {
		m.(map[string]any)["part"] = ps.at[partOf(rs[i])].id
	}
	items = []any{}
	if ps.private != nil {
		return messages, items, nil, nil
	}
	if working, err = c.e.working(ps.agent); err != nil {
		return nil, nil, nil, err
	}
	from, to := ps.span(lo, hi)
	timed, err := c.e.itemsIn(ps.agent, from, to, working["turn_running"] == true)
	if err != nil {
		return nil, nil, nil, err
	}
	type line struct {
		part int
		item map[string]any
	}
	lines := make([]line, 0, len(timed))
	for _, it := range timed {
		if part := ps.of(it["id"].(int64) / 1_000_000); part >= lo && part <= hi { // a plan item of a turn that began in an earlier part is that part's
			lines = append(lines, line{part, it})
		}
	}
	bash, err := c.e.bashByLine(ps.agent, from, to)
	if err != nil {
		return nil, nil, nil, err
	}
	for _, b := range bash {
		part := ps.of(b.ran.At)
		if b.line != nil { // what a line printed is in the line's part, however late it ran
			part = partOf(b.line)
		}
		if part >= lo && part <= hi {
			lines = append(lines, line{part, bashItemOf(b.ran, b.line.i("id"))})
		}
	}
	slices.SortStableFunc(lines, func(a, b line) int {
		return cmp.Or(cmp.Compare(a.part, b.part), cmp.Compare(a.item["id"].(int64), b.item["id"].(int64)))
	})
	for _, l := range lines {
		l.item["part"] = ps.at[l.part].id
		items = append(items, l.item)
	}
	return messages, items, working, nil
}

// stepsIn are agent's replies, tool calls, thinking, prompt cards and session starts from second from up to, not in, second to. turn is
// whether its turn runs. limit keeps the newest replies and the newest calls, 0 all.
func (e *Env) stepsIn(agent string, from, to int64, turn bool, limit int) ([]map[string]any, error) {
	texts, err := transcript.RepliesIn(e.DB, agent, from, to, limit)
	if err != nil {
		return nil, err
	}
	runs, err := cmdruns.Replies(e.DB)
	if err != nil {
		return nil, err
	}
	var items []map[string]any
	for _, t := range texts {
		items = append(items, e.replyItemOf(t, runs[t.ID]))
	}
	tools, err := e.chatToolRows(agent, transcript.ToolWindow{From: from, To: to, Limit: limit})
	if err != nil {
		return nil, err
	}
	steps, err := e.toolItems(agent, tools, turn)
	if err != nil {
		return nil, err
	}
	items = append(items, onePlanItem(steps)...)
	blocks, err := query(e.DB, "SELECT * FROM prompt_blocks WHERE agent = ? AND first_seen >= ? AND first_seen < ?", agent, from, to)
	if err != nil {
		return nil, err
	}
	for _, b := range blocks {
		item, err := e.promptItemFor(agent, b)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	starts, err := chatStarts(e.DB, "agent = ? AND ts >= ? AND ts < ?", agent, from, to)
	if err != nil {
		return nil, err
	}
	for _, s := range starts {
		if item, ok := sessionItemOf(s); ok {
			items = append(items, item)
		}
	}
	return items, nil
}

// itemsIn are agent's transcript items of that span, of every source but its ! lines' output: its steps (stepsIn) and the events that are
// lines of its chat.
func (e *Env) itemsIn(agent string, from, to int64, turn bool) ([]map[string]any, error) {
	const all = 0
	items, err := e.stepsIn(string(agent), from, to, turn, all)
	if err != nil {
		return nil, err
	}
	const span = " AND ts >= ? AND ts < ?"
	kinds := lineKinds()
	evs, err := query(e.DB, eventLineSelect+" WHERE id IN (SELECT id FROM events WHERE agent = ? AND kind IN ("+sqltext.Marks(len(kinds))+")"+span+
		" UNION ALL SELECT id FROM events WHERE kind = 'task_turn_pop' AND "+actor.PersonSQL("agent")+" AND json_extract(payload, '$.to') = ?"+span+
		" UNION ALL SELECT id FROM events WHERE kind = 'task_unblocked'"+span+")",
		append(append([]any{agent}, anySlice(kinds)...), from, to, agent, from, to, from, to)...)
	if err != nil {
		return nil, err
	}
	label := func(a string) string { return team.AccountName(e.DB, e.Home, a) }
	for _, ev := range evs {
		if item, of, ok := eventLineOf(ev, label); ok && of == agent {
			items = append(items, item)
		}
	}
	return items, nil
}

// eventLineSelect reads the events rows eventLineOf takes: freed is the agent an unblocked task's word was sent to, turned whether a
// comment went with a turn put on a person, which is its line.
var eventLineSelect sqltext.SQL = "SELECT id, ts, agent, kind, payload, " + commentBodySQL + ", " +
	"CASE WHEN kind = 'task_unblocked' THEN (SELECT r.target FROM requests r WHERE r.id = json_extract(events.payload, '$.request_id')) END AS freed, " +
	"(SELECT title FROM tasks WHERE tasks.id = json_extract(events.payload, '$.task_id')) AS task_title, " +
	"CASE WHEN kind = 'comment_add' THEN EXISTS (SELECT 1 FROM events t WHERE t.kind IN ('task_turn_push', 'task_turn_ask') AND t.agent = events.agent AND " +
	sqltext.ReplaceAll(eventTask, "payload", "t.payload") + " = json_extract(events.payload, '$.task_id') AND " +
	"json_extract(t.payload, '$.comment') = json_extract(events.payload, '$.comment') AND (" + actor.PersonSQL("json_extract(t.payload, '$.to')") +
	" OR " + actor.PersonSQL("json_extract(t.payload, '$.agent')") + ")) END AS turned FROM events"

// lineKinds are the events by an agent that are lines of its own chat.
func lineKinds() []string {
	kinds := append([]string{"comment_add", "task_turn_push", "task_turn_ask", "block_task", "unblock_task"}, ownKinds...)
	for _, k := range taskCardKinds() {
		if k != "task_unblocked" {
			kinds = append(kinds, k)
		}
	}
	return kinds
}

// eventLineOf is an event as a line of chat.page and the agent whose chat it is in; false for one that is none. A task change is in the chat
// of the agent that made it, whoever holds the task now, and one a person made in none; an unblocked task is in the chat of the agent told
// to go on with it.
func eventLineOf(ev row, label func(string) string) (item map[string]any, agent string, ok bool) {
	if item, ok := ownItemOf(ev, label); ok {
		return item, ev.str("agent"), true
	}
	if item, agent, ok := commentCardOf(ev); ok {
		return item, agent, true
	}
	kind, who, p := ev.str("kind"), ev.str("agent"), decodeObject(ev.str("payload"))
	if kind == "task_unblocked" {
		item, ok := taskItemOf(ev)
		if ok {
			item["task_event"].(map[string]any)["title"] = ev.str("task_title")
		}
		return item, ev.str("freed"), ok
	}
	if actor.IsPerson(who) || inBatchCard(ev, who) {
		return nil, "", false
	}
	tid, isInt := rpc.AsInt(p["task_id"])
	switch kind {
	case batchKind:
		item, ok := taskItemOf(ev)
		return item, who, ok
	case "comment_add":
		comment, _ := rpc.AsInt(p["comment"])
		if !isInt || ev.i("turned") != 0 && !db.ToPerson(ev.str("comment_body")) { // the turn is the line, unless its comment is (commentCardOf)
			return nil, "", false
		}
		return commentItem(ev, tid, comment, "comment", text(p["now"])), who, true
	}
	event := transcriptEvents[kind]
	if kind == "block_task" || kind == "unblock_task" {
		event = "changed"
	}
	if event == "" || !isInt {
		return nil, "", false
	}
	item = taskEventItem(ev, event, tid, p)
	body := item["task_event"].(map[string]any)
	title := ev.str("task_title")
	body["title"] = title
	fields := []any{}
	for _, f := range fieldRows(kind, who, p, title) {
		if f["field"] == "assignee" {
			body["assignee"] = f["now"]
		}
		fields = append(fields, map[string]any{"field": f["field"], "was": rowText(f["was"].(string)), "now": rowText(f["now"].(string))})
	}
	if event != "changed" {
		return item, who, true
	}
	if state, ok := historyState(kind, p); ok {
		fields = append(fields, map[string]any{"field": "state", "now": state})
	}
	body["fields"] = fields
	return item, who, true
}

// namedTasks are the ids of the tasks messages and items name, in order.
func namedTasks(messages, items []any) []int64 {
	named := map[int64]bool{}
	name := func(v any) {
		if id, ok := v.(int64); ok && id != 0 {
			named[id] = true
		}
	}
	for _, m := range messages {
		for _, t := range m.(map[string]any)["tasks"].([]any) {
			name(t.(map[string]any)["id"])
		}
		name(m.(map[string]any)["request_task"])
	}
	for _, i := range items {
		it := i.(map[string]any)
		for kind, key := range map[string]string{"task_event": "task", "task_comment": "task", "concurrent_work": "task_id"} {
			if body, ok := it[kind].(map[string]any); ok {
				name(body[key])
				name(body["closed_task"])
			}
		}
		if batch, ok := it["task_batch"].(map[string]any); ok {
			tasks, _ := batch["tasks"].([]any)
			for _, t := range tasks {
				name(t.(map[string]any)["task"])
			}
		}
	}
	return slices.Sorted(maps.Keys(named))
}

// tasksNamed are the rows of the tasks messages and items name, as tasks.list gives them to c.
func (e *Env) tasksNamed(c *rpc.Conn, messages, items []any) ([]any, error) {
	out := []any{}
	for ids := range slices.Chunk(namedTasks(messages, items), maxLimit) {
		asked := make([]any, len(ids))
		for i, id := range ids {
			asked[i] = json.Number(strconv.FormatInt(id, 10))
		}
		got, err := e.tasksList(c, map[string]any{"ids": asked, "everyone": true})
		if err != nil {
			return nil, err
		}
		out = append(out, got.(map[string]any)["items"].([]any)...)
	}
	return out, nil
}

// ranBash is a command a session of an agent ran with !, and the person's message that sent it, nil for one typed at the terminal.
type ranBash struct {
	ran  transcript.Bash
	line row
}

// bashByLine are the commands of agent's sessions a person's ! line went to: of each such session that was open in, or had a line sent in,
// the seconds from up to to, or has no start on record, every command it ran.
func (e *Env) bashByLine(agent string, from, to int64) ([]ranBash, error) {
	sent, err := query(e.DB, "SELECT id, ts, typed_at, landed_at, typed_session FROM requests WHERE target = ? AND "+bashRowsSQL+" ORDER BY id", agent)
	if err != nil || len(sent) == 0 {
		return nil, err
	}
	starts, err := query(e.DB, "SELECT session_id, ts FROM session_starts WHERE agent = ? ORDER BY id", agent)
	if err != nil {
		return nil, err
	}
	open, known := map[string]bool{}, map[string]bool{}
	for i, s := range starts {
		known[s.str("session_id")] = true
		if s.i("ts") < to && (i+1 == len(starts) || starts[i+1].i("ts") >= from) {
			open[s.str("session_id")] = true
		}
	}
	lines := map[string][]row{}
	for _, r := range sent {
		session, err := e.sessionTypedInto(agent, r)
		if err != nil {
			return nil, err
		}
		if session == "" {
			continue
		}
		lines[session] = append(lines[session], r)
		if !known[session] || r.i("ts") >= from && r.i("ts") <= to { // with no start on record, it may have been open at any time
			open[session] = true
		}
	}
	var out []ranBash
	for session, rs := range lines {
		if !open[session] {
			continue
		}
		path := (&handoff.Env{Home: e.Home}).FindTranscript(session, "")
		if path == "" {
			continue
		}
		commands, err := transcript.BashCommands(path)
		if err != nil {
			continue // the transcript went between finding it and opening it: as if not found
		}
		byID := map[int64]row{}
		for _, r := range rs {
			byID[r.i("id")] = r
		}
		for i, id := range pairBash(rs, commands) {
			out = append(out, ranBash{commands[i], byID[id]})
		}
	}
	return out, nil
}
