package reads

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/taskresult"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

const eventTask = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END"

// taskEventsSQL is every event of one task, oldest first: task.get's events.
const taskEventsSQL = "SELECT id, ts, agent, kind, payload FROM events WHERE " + eventTask + " = ? ORDER BY id"

// duration is the spec's Duration in the largest whole unit: 2h, 90m, 1d.
func duration(secs int64) string {
	for _, u := range []struct {
		name string
		size int64
	}{{"d", 86400}, {"h", 3600}, {"m", 60}} {
		if secs%u.size == 0 {
			return fmt.Sprintf("%d%s", secs/u.size, u.name)
		}
	}
	return fmt.Sprintf("%ds", secs)
}

// openTask is ended in SQL, negated: a task with no done evidence that was not discarded.
const openTask = "COALESCE(done_evidence, '') = '' AND COALESCE(discarded_by, '') = ''"

// board is what the state of a task needs, read in a handful of queries (db.TaskState over every task at once): the
// tasks begun on a founder's message, the ones with a request out, the ones with an open blocker, what every owner
// holds now.
type board struct {
	begun    map[int64]bool
	sent     map[int64]bool
	blocked  map[int64]bool // has an open blocker (waitEdges.blockers)
	waits    *waitEdges
	current  map[string]int64
	paused   bool       // the founder's pause of new work is in force
	team     *team.Team // read on first use, once per board
	teamRead bool
	graph    *waitGraph        // read on first use, once per board
	owner    *bool             // personIsOwner, read on first use
	names    map[string]Ident  // Idents, read on first use
	away     map[string]string // Env.AgentAway by agent, asked once per board
}

// agentAway is Env.AgentAway of agent, asked once per board.
func (b *board) agentAway(e *Env, agent string) string {
	if e.AgentAway == nil {
		return ""
	}
	why, asked := b.away[agent]
	if !asked {
		if b.away == nil {
			b.away = map[string]string{}
		}
		why = e.AgentAway(agent)
		b.away[agent] = why
	}
	return why
}

// openerName is how a status names a task's opener: an agent or a person by name (a person who has not named themself by their
// handle), and "its opener" for one with neither or a key nothing knows (a retired agent): never by key.
func (b *board) openerName(e *Env, key string) (string, error) {
	k, id, ok := actor.Parse(key)
	switch {
	case !ok:
		return key, nil // an old row's word, not a key
	case k == actor.Agent:
		if name := b.agentName(e, key); name != key {
			return name, nil
		}
	case k == actor.Person:
		name, handle, err := team.Named(e.DB, id)
		if err != nil && !errors.Is(err, team.ErrNoPerson) {
			return "", err
		}
		if name != "" {
			return name, nil
		}
		if handle != "" {
			return "@" + handle, nil
		}
	}
	return "its opener", nil
}

// agentName is the name of the agent whose key is key, as a person reads it, the agents read once per board; key itself for one no agent
// has, or anyone else.
func (b *board) agentName(e *Env, key string) string {
	if actor.KindOf(key) != actor.Agent {
		return key
	}
	if b.names == nil {
		b.names, _ = Idents(e.DB)
		if b.names == nil {
			b.names = map[string]Ident{}
		}
	}
	if name := b.names[key].Name; name != "" {
		return name
	}
	return key
}

// personIsOwner is Env.personIsOwner, read once per board.
func (b *board) personIsOwner(e *Env) (bool, error) {
	if b.owner == nil {
		owner, err := e.personIsOwner()
		if err != nil {
			return false, err
		}
		b.owner = &owner
	}
	return *b.owner, nil
}

// teamOf is the team file, read once per board.
func (b *board) teamOf(home string) *team.Team {
	if !b.teamRead {
		b.team, _ = team.LoadTeam(home)
		b.teamRead = true
	}
	return b.team
}

func (e *Env) loadBoard() (*board, error) { return e.loadBoardOf(nil) }

// loadBoardOf is the board as the tasks ids read it; nil reads every task.
func (e *Env) loadBoardOf(ids []int64) (*board, error) {
	b := &board{begun: map[int64]bool{}, sent: map[int64]bool{}, blocked: map[int64]bool{}, current: map[string]int64{}}
	if p, err := db.GetPause(e.DB, time.Now()); err != nil {
		return nil, err
	} else {
		b.paused = p != nil
	}
	var args []any
	of := func(col sqltext.SQL) sqltext.SQL {
		if ids == nil {
			return ""
		}
		return " AND " + col + " IN (" + sqltext.Marks(len(ids)) + ")"
	}
	if ids != nil {
		args = anySlice(ids)
	}
	var begunTask sqltext.SQL = "CASE WHEN json_valid(e.payload) THEN json_extract(e.payload, '$.task_id') END"
	rows, err := query(e.DB, "SELECT DISTINCT "+begunTask+" AS t FROM events e WHERE kind = 'task_begin'"+
		of(begunTask)+db.SinceRelease(begunTask), args...)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r["t"] != nil {
			b.begun[r.i("t")] = true
		}
	}
	if rows, err = query(e.DB, "SELECT id FROM tasks WHERE sent_at IS NOT NULL"+of("id"), args...); err != nil {
		return nil, err
	}
	for _, r := range rows {
		b.sent[r.i("id")] = true
	}
	if b.waits, err = e.waitEdgesOf(); err != nil {
		return nil, err
	}
	for id, on := range b.waits.blockers {
		b.blocked[id] = len(on) > 0
	}
	if rows, err = query(e.DB, "SELECT agent, current_task FROM agent_state WHERE current_task IS NOT NULL"); err != nil {
		return nil, err
	}
	for _, r := range rows {
		b.current[r.str("agent")] = r.i("current_task")
	}
	return b, nil
}

// holds is whether the task is the one its owner holds: the founder and the gates hold none, and every task of theirs reads as held.
func (b *board) holds(t row) bool {
	held, has := b.current[actingOf(t)]
	return actor.IsPerson(actingOf(t)) || actingOf(t) == db.Gate || has && held == t.i("id")
}

// busy says which other task t's acting agent holds now, as "<agent> is on T<n>"; empty when it holds none or holds t.
func (b *board) busy(t row) string {
	if cur, has := b.current[actingOf(t)]; has && cur != t.i("id") {
		return fmt.Sprintf("%s is on T%d", addr.Ref(actingOf(t)), cur)
	}
	return ""
}

// state is one of draft, queued, doing, done, discarded: verdict.TaskState of the board's facts for t.
func (b *board) state(t row) string {
	id := t.i("id")
	// as db.pauseHolds: the pause holds a task its acting agent was not told and did not begin
	pauseHolds := b.paused && !b.begun[id] && !t.set("delivered_at") && !actor.IsPerson(actingOf(t)) && actingOf(t) != db.Gate
	return verdict.TaskState(verdict.TaskFacts{Discarded: t.str("discarded_by") != "", Done: t.str("done_evidence") != "",
		Begun: b.begun[id], Sent: b.sent[id], Held: b.holds(t), Blocked: b.blocked[id], Queued: t.str("queued_by") != "", PauseHolds: pauseHolds})
}

// openTasks are the open tasks in priority then number order.
func (e *Env) openTasks() ([]row, error) {
	return query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE "+openTask+" ORDER BY priority, id")
}

func (e *Env) tasksList(c *rpc.Conn, params map[string]any) (any, error) {
	owner, err := optStr(params, "owner")
	if err != nil {
		return nil, err
	}
	acting, err := optStr(params, "acting") // who acts on it now: its top turn's agent, else its owner
	if err != nil {
		return nil, err
	}
	closer, err := optStr(params, "reporter") // who the task answers to: its reporter, else as askerFrom
	if err != nil {
		return nil, err
	}
	opener, err := optStr(params, "from")
	if err != nil {
		return nil, err
	}
	state, err := optStr(params, "state")
	if err != nil {
		return nil, err
	}
	parent, err := optInt(params, "parent")
	if err != nil {
		return nil, err
	}
	under, err := optInt(params, "under")
	if err != nil {
		return nil, err
	}
	request, err := optInt(params, "request")
	if err != nil {
		return nil, err
	}
	mine, err := rpc.OptBool(params, "my_requests") // the founder's requests: tasks that are a request of their own
	if err != nil {
		return nil, err
	}
	decidedSince, err := optTime(params, "decided_since") // tasks the founder answered a turn of since then, open or closed
	if err != nil {
		return nil, err
	}
	before, err := optInt(params, "before")
	if err != nil {
		return nil, err
	}
	ids, err := optTaskIDs(params, "ids")
	if err != nil {
		return nil, err
	}
	if ids != nil {
		if params["before"] != nil {
			return nil, rpc.BadParam("ids does not go with before", "before")
		}
		if o := params["order"]; o == "closed" || o == "decided" {
			return nil, rpc.BadParam(fmt.Sprintf("ids does not go with order %v", o), "order")
		}
	}
	decider := ""
	if decidedSince != nil {
		decider = e.person()
	}
	byKey, keyArgs, keyAt, keyID, err := keyedOrder(params, state, before, decider)
	if err != nil {
		return nil, err
	}
	limit, err := pageLimit(params)
	if err != nil {
		return nil, err
	}
	if ids != nil && params["limit"] == nil {
		limit = max(len(ids), 1)
	}
	withEnded, err := rpc.OptBool(params, "all")
	if err != nil {
		return nil, err
	}
	everyone, err := rpc.OptBool(params, "everyone")
	if err != nil {
		return nil, err
	}
	tags, err := optTags(params, "tags")
	if err != nil {
		return nil, err
	}
	turn, err := rpc.OptBool(params, "my_turn") // the open tasks the caller acts on that wait on it: queued or doing, not draft or answered
	if err != nil {
		return nil, err
	}
	if turn {
		if acting != nil {
			return nil, rpc.BadParam("my_turn is the tasks the caller acts on: it takes no acting", "acting")
		}
		me := c.Caller.Actor()
		acting = &me
	}
	if !everyone && c.Caller.Role == "agent" {
		for _, name := range []*string{owner, acting, closer} {
			if name != nil && *name != c.Caller.Key {
				return nil, rpc.Refused(fmt.Sprintf("%s is not you: everyone shows every team's tasks", *name), "", "")
			}
		}
	}
	// The filter is SQL, so a board of thousands is not loaded to show a few. Only the state's last step (draft, queued or doing) is
	// the board's, read for the rows the SQL kept.
	where, args := []sqltext.SQL{"1 = 1"}, []any{}
	cond := func(sql sqltext.SQL, a ...any) {
		where = append(where, sql)
		args = append(args, a...)
	}
	if !(withEnded || ids != nil || under != nil || request != nil || decidedSince != nil || (state != nil && (*state == "done" || *state == "discarded" || *state == "closed"))) {
		cond(openTask)
	}
	if state != nil {
		switch *state {
		case "discarded":
			cond("COALESCE(discarded_by, '') != ''")
		case "done":
			cond("COALESCE(discarded_by, '') = '' AND COALESCE(done_evidence, '') != ''")
		case "closed":
			cond("(COALESCE(discarded_by, '') != '' OR COALESCE(done_evidence, '') != '')")
		}
	}
	for _, f := range []struct {
		col sqltext.SQL
		v   *string
	}{{"owner", owner}, {db.ActingSQL("tasks"), acting}, {"opened_by", opener}, {askerSQL, closer}} {
		if f.v != nil {
			cond(f.col+" = ?", *f.v)
		}
	}
	if !everyone && c.Caller.Role == "agent" { // a task is in scope by its assignee or its owner
		cond("(owner = ? OR "+askerSQL+" = ?)", c.Caller.Key, c.Caller.Key)
	}
	if parent != nil {
		cond("parent_task = ?", *parent)
	}
	if under != nil {
		cond("id IN (WITH RECURSIVE story(id) AS (SELECT ? UNION SELECT k.id FROM tasks k JOIN story ON k.parent_task = story.id) SELECT id FROM story)", *under)
	}
	if request != nil {
		cond("id IN ("+requestTreeSQL+")", *request, *request)
	}
	if mine {
		cond("request = id")
	}
	if decidedSince != nil {
		cond("id IN (SELECT "+eventTask+" FROM events WHERE agent = ? AND ts >= ? AND "+decisionSQL+")", e.person(), *decidedSince)
	}
	if ids != nil {
		cond("id IN ("+sqltext.Marks(len(ids))+")", ids...)
	}
	if before != nil {
		cond("id < ?", *before)
	}
	if keyID != 0 {
		cond("("+byKey+" < ? OR ("+byKey+" = ? AND id < ?))", slices.Concat(keyArgs, []any{keyAt}, keyArgs, []any{keyAt, keyID})...)
	}
	for _, tag := range tags {
		cond("EXISTS (SELECT 1 FROM task_tags g WHERE g.task_id = tasks.id AND g.tag = ?)", tag)
	}
	var page sqltext.SQL
	var pageArgs []any
	sqlDecides := state == nil && !turn // my_turn leaves out drafts, which only the board knows
	if state != nil {
		sqlDecides = *state == "done" || *state == "discarded" || *state == "closed"
	}
	if state != nil && (*state == "open" || *state == "draft") {
		limit = math.MaxInt32 // every row: a board's open and draft tasks are not paged
	}
	if sqlDecides { // SQL alone decides: it pages too
		page, pageArgs = " LIMIT ?", []any{limit + 1}
	}
	var order, key sqltext.SQL = "id DESC", "0"
	var keyOrderArgs []any
	if byKey != "" {
		order, key, keyOrderArgs = byKey+" DESC, id DESC", byKey, keyArgs
	}
	shown, err := query(e.DB, "SELECT *, "+taskActing+", "+key+" AS order_key FROM tasks WHERE "+sqltext.Join(where, " AND ")+" ORDER BY "+order+page,
		slices.Concat(keyOrderArgs, args, keyOrderArgs, pageArgs)...)
	if err != nil {
		return nil, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	type item struct {
		t     row
		state string
	}
	var rows []item
	for _, t := range shown {
		if st := b.state(t); (state == nil || stateIs(*state, st)) && (!turn || st == "queued" || st == "doing") {
			rows = append(rows, item{t, st})
		}
	}
	var listed []int64
	for _, r := range rows[:min(limit, len(rows))] {
		listed = append(listed, r.t.i("id"))
	}
	spent, err := e.usageEnv().TaskSpend(e.DB, listed)
	if err != nil {
		return nil, err
	}
	shownRows := make([]row, 0, len(listed))
	for _, r := range rows[:min(limit, len(rows))] {
		shownRows = append(shownRows, r.t)
	}
	f, err := e.factsOf(shownRows, c.Caller.Role != "agent") // an agent's list carries no unread counts
	if err != nil {
		return nil, err
	}
	items := []any{}
	var last row
	for i, r := range rows {
		if i >= limit {
			break
		}
		task, err := e.taskOf(r.t, r.state, b, f)
		if err != nil {
			return nil, err
		}
		if s := spent[r.t.i("id")]; s != nil {
			task["spent_usd"] = s.USD
		}
		items = append(items, task)
		last = r.t
	}
	out := map[string]any{"items": items, "more": len(rows) > limit}
	if byKey != "" && len(rows) > limit {
		out["next"] = keyCursor(last.i("order_key"), last.i("id"))
	}
	return out, nil
}

// stateIs is whether a task in state st is in the state a list asks for: a state of its own, or open (queued or doing) or closed (done or
// discarded).
func stateIs(want, st string) bool {
	switch want {
	case "open":
		return st == "queued" || st == "doing"
	case "closed":
		return st == "done" || st == "discarded"
	}
	return st == want
}

// optTaskIDs is a list of at most maxLimit task numbers under key, nil when absent.
func optTaskIDs(params map[string]any, key string) ([]any, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok || len(items) > maxLimit {
		return nil, rpc.BadParam(fmt.Sprintf("%s is a list of at most %d task numbers", key, maxLimit), key)
	}
	out := make([]any, len(items))
	for i, it := range items {
		n, ok := rpc.AsInt(it)
		if !ok {
			return nil, rpc.BadParam(key+" is a list of task numbers", key)
		}
		out[i] = n
	}
	return out, nil
}

// closedAtSQL is when a task was closed: the time it was discarded, else the time it was done.
const closedAtSQL = "(CASE WHEN COALESCE(discarded_by, '') != '' THEN COALESCE(discarded_at, 0) ELSE COALESCE(done_at, 0) END)"

// decidedSQL is the newest decision of person on a task (Task.decided) as the id of its event: events are numbered as they are written,
// so the id orders decisions by time and, unlike the time, never ties. person is a key actor.Parse accepts, so it is safe inline.
const decidedSQL = "(SELECT MAX(id) FROM events WHERE agent = ? AND " + eventTask + " = tasks.id AND " + decisionSQL + ")"

func keyCursor(at, id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%d", at, id)))
}

// keyedOrder reads order and cursor: the SQL a list goes by before id ("" for id alone: order closed by close time, order decided by
// decider's newest decision), and where the cursor says to go on from (id 0 is the start).
func keyedOrder(params map[string]any, state *string, before *int64, decider string) (key sqltext.SQL, keyArgs []any, at, id int64, err error) {
	order, err := optStr(params, "order")
	if err != nil {
		return "", nil, 0, 0, err
	}
	cursor, err := optStr(params, "cursor")
	if err != nil {
		return "", nil, 0, 0, err
	}
	by := "id"
	if order != nil {
		by = *order
	}
	switch by {
	case "id":
	case "closed":
		key = closedAtSQL
	case "decided":
		if actor.IsPerson(decider) {
			key, keyArgs = decidedSQL, []any{decider}
		}
	default:
		return "", nil, 0, 0, rpc.BadParam("order is id, closed or decided", "order")
	}
	switch {
	case by == "closed" && (state == nil || (*state != "done" && *state != "discarded" && *state != "closed")):
		return "", nil, 0, 0, rpc.BadParam("order closed needs state done, discarded or closed", "order")
	case by == "decided" && key == "":
		return "", nil, 0, 0, rpc.BadParam("order decided needs decided_since", "order")
	case by != "closed" && state != nil && *state == "closed":
		return "", nil, 0, 0, rpc.BadParam("state closed needs order closed", "order")
	case key != "" && before != nil:
		return "", nil, 0, 0, rpc.BadParam("order "+by+" pages by cursor, not before", "before")
	case key == "" && cursor != nil:
		return "", nil, 0, 0, rpc.BadParam("cursor goes with order closed or decided", "cursor")
	case cursor == nil:
		return key, keyArgs, 0, 0, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(*cursor)
	if err == nil {
		_, err = fmt.Sscanf(string(raw), "%d:%d", &at, &id)
	}
	if err != nil || id <= 0 {
		return "", nil, 0, 0, rpc.BadParam("cursor is not one this daemon gave", "cursor")
	}
	return key, keyArgs, at, id, nil
}

func (e *Env) firstRequest(tid int64) (row, error) {
	// The link's rowid is selected because it is ordered by: without it the join reads every request of every store (likewise below).
	return queryOne(e.DB, "SELECT r.*, l.rowid AS linked FROM task_requests l JOIN requests r ON r.id = l.request_id "+
		"WHERE l.task_id = ? ORDER BY l.rowid LIMIT 1", tid)
}

// askerSQL is askerFrom as a column of a tasks row. The + keeps the planner off requests_requester, which would read every request
// of a person's for each task.
const askerSQL = "COALESCE(NULLIF(reporter, ''), (SELECT requester FROM (SELECT r.requester, l.rowid FROM task_requests l JOIN requests r ON r.id = l.request_id " +
	"WHERE l.task_id = tasks.id AND +r.requester GLOB 'p[0-9]*' ORDER BY l.rowid LIMIT 1)), opened_by)"

// askerFrom is who task row t answers to when it closes. Its reporter when one was set; else person, the sender of the first request
// linked to it that a person sent; else whoever opened it.
func askerFrom(t row, person string) string {
	switch {
	case t.str("reporter") != "":
		return t.str("reporter")
	case person != "":
		return person
	}
	return t.str("opened_by")
}

// requestedBy is the person whose request task row t is, nil when it is no request of its own or no person is found: its reporter or its
// opener, else origin, the person whose message it became a request from, else linked, the sender of the first request linked to it that a
// person sent.
func requestedBy(t row, origin, linked string) any {
	if !ownRequest(t) {
		return nil
	}
	for _, who := range []string{t.str("reporter"), t.str("opened_by"), origin, linked} {
		if actor.IsPerson(who) {
			return who
		}
	}
	return nil
}

// ownRequest is whether task row t is a founder request of its own (Task.my_request).
func ownRequest(t row) bool { return t.set("request") && t.i("request") == t.i("id") }

// originsIn is, for each task of ids that became a request from a person's message, that person.
func (e *Env) originsIn(ids []int64) (map[int64]string, error) {
	return e.sendersIn("SELECT t.id, r.requester FROM tasks t JOIN requests r ON r.id = t.from_request "+
		"WHERE t.id IN ("+sqltext.Marks(len(ids))+") AND +r.requester GLOB 'p[0-9]*'", ids) // + as in askerSQL
}

// personsIn is, for each task of ids with a request a person sent linked, the sender of the first of them.
func (e *Env) personsIn(ids []int64) (map[int64]string, error) {
	return e.sendersIn("SELECT l.task_id AS id, r.requester, l.rowid AS linked FROM task_requests l JOIN requests r ON r.id = l.request_id "+
		"WHERE l.task_id IN ("+sqltext.Marks(len(ids))+") AND +r.requester GLOB 'p[0-9]*' ORDER BY l.rowid DESC", ids) // newest first, so the first link's sender is written last; + as in askerSQL
}

// sendersIn is the requester the query answers for each task id, the last row's when a task has several; ids are its IN list.
func (e *Env) sendersIn(sql sqltext.SQL, ids []int64) (map[int64]string, error) {
	rows, err := query(e.DB, sql, db.Args(ids)...)
	out := map[int64]string{}
	for _, r := range rows {
		out[r.i("id")] = r.str("requester")
	}
	return out, err
}

func (e *Env) blockers(tid int64) ([]row, error) {
	return query(e.DB, "SELECT t.*, "+taskActingT+" FROM tasks t JOIN task_blocks b ON b.blocks_on = t.id "+
		"WHERE b.task_id = ? AND "+db.BlockingSQL("t")+" ORDER BY t.id", tid)
}

// taskOf is the spec's Task: the row as the board shows it, without its body; f holds its facts.
func (e *Env) taskOf(t row, state string, b *board, f *taskFacts) (map[string]any, error) {
	id := t.i("id")
	waits, rec := f.waits[id], f.holds[id]
	hold := waitLine(rec, state, b.busy(t))
	clock := taskClock(t, state, f)
	blockedBy, waitList := openWaits(waits), make([]any, len(waits))
	for i, w := range waits {
		waitList[i] = map[string]any{"task": w.i("task"), "open": w.i("open") == 1}
	}
	waiting, waitSince := waitingOf(t, state, waits, rec, f)
	st, err := e.statusOf(t, state, waiting, waitSince, f.later[id], b)
	if err != nil {
		return nil, err
	}
	const includeLaterTurns = false
	task := map[string]any{
		"blocked_by": blockedBy, "waits": waitList, "waiting": mapOrNil(waiting), "time": clock, "status": st.Map(),
		"asker": askerFrom(t, f.founders[id]), "id": id, "from": t.str("opened_by"), "to": t.str("owner"), "acting": e.shownActing(t, state, f), "title": t.str("title"), "state": state, "time_box": nil,
		"parent": t.intOrNil("parent_task"), "request": t.intOrNil("request"), "role": b.teamOf(e.Home).TaskRole(t.str("owner")), "created": ts(t["created_at"]), "delivered": ts(t["delivered_at"]),
		"turns": turnsJSON(f.turns[id], f.turnEvs[id], includeLaterTurns), "done": ts(t["done_at"]), "priority": t.i("priority"), "hold_reason": hold, "block_reason": blockReason(waits), "evidence": t.strOrNil("done_evidence"), "spent_usd": nil,
	}
	runsOn, err := e.runsOn(t, f)
	if err != nil {
		return nil, err
	}
	task["runs_on"] = runsOn
	if move, ok := f.moveActions["t"+fmt.Sprint(id)]; ok && move.VisibleToHolder(t.str("acting")) {
		task["last_action"] = move.Listed()
	}
	active := max(t.i("created_at"), t.i("edited_at"), t.i("done_at"), t.i("discarded_at"))
	reqs := f.reqs[id]
	linked := make([]map[string]any, len(reqs))
	for i, r := range reqs {
		active = max(active, r.i("touched"))
		linked[i] = map[string]any{"id": r.i("id"), "ref": r.str("ref"), "name": f.names[strings.ToLower(r.str("ref"))], "from": r.str("requester"), "to": r.str("target"),
			"state": r.str("state"), "at": ts(r["ts"])}
	}
	tags := f.tags[id]
	if tags == nil {
		tags = []string{}
	}
	task["last_activity"], task["edited_by"], task["requests"], task["tags"] = ts(active), t.strOrNil("edited_by"), linked, tags
	withUnread(task, f.unread[id])
	task["discarded"] = nil
	task["pr"], task["pr_repo"] = t.intOrNil("pr"), t.strOrNil("pr_repo")
	task["watch"] = nil
	if t.set("watch_vendor") {
		task["watch"] = map[string]any{"vendor": t.str("watch_vendor"), "target": t.str("watch_target"), "until": t.str("watch_until"),
			"label": t.str("watch_label"), "result": t.strOrNil("watch_result"), "closes": t.intOrNil("watch_closes")}
	}
	if t.str("discarded_by") != "" {
		d := map[string]any{"by": t.str("discarded_by"), "reason": t.str("discard_reason"), "at": ts(t["discarded_at"]), "withdrew": []any{}, "batch": nil}
		p := f.discards[id]
		if w, ok := p["withdrew"].([]any); ok {
			d["withdrew"] = w
		}
		d["batch"] = p["batch"]
		task["discarded"] = d
	}
	task["decided"] = f.decided[id]
	task["my_request"], task["requested_by"] = ownRequest(t), requestedBy(t, f.origins[id], f.founders[id])
	task["mismatch"] = taskMismatch(t, state)
	if t.i("timeout_s") != 0 {
		task["time_box"] = duration(t.i("timeout_s"))
	}
	return task, nil
}

func (e *Env) runsOn(t row, f *taskFacts) (any, error) {
	device := f.devices[t.i("id")]
	if device == "" {
		return nil, nil
	}
	holder := actingOf(t)
	if actor.IsPerson(holder) {
		holder = t.str("owner")
	}
	person := t.str("run_as")
	if person == "" {
		if f.runOwners == nil {
			f.runOwners = map[string]string{}
		}
		var ok bool
		if person, ok = f.runOwners[holder]; !ok {
			var err error
			person, err = addr.OwnerOf(e.DB, holder)
			if err != nil {
				return nil, err
			}
			f.runOwners[holder] = person
		}
	}
	return map[string]any{"person": person, "device": device}, nil
}

// A Send back from Ready writes a verdict and a pop with the same comment. Matching them keeps an ordinary send-back distinct
// and leaves a redo after automatic approval out, since there was no Ready turn to pop.
const readyRedoSQL = "json_extract(events.payload, '$.outcome') = '" + db.TurnSendBack +
	"' AND EXISTS (SELECT 1 FROM events verdict WHERE kind = '" + db.VerdictKind + "' AND " + eventTask +
	" = " + eventTaskOfOuter + " AND verdict.agent = events.agent AND verdict.id < events.id " +
	"AND json_extract(verdict.payload, '$.verdict') = '" + db.VerdictRedo + "' " +
	"AND json_extract(verdict.payload, '$.comment') = json_extract(events.payload, '$.comment'))"

const eventTaskOfOuter = "CASE WHEN json_valid(events.payload) THEN json_extract(events.payload, '$.task_id') END"

// decisionSQL is used with the reader's person as the event author. Automatic approvals have a system author.
const decisionSQL = "kind IN ('task_turn_pop', '" + db.VerdictKind + "') AND json_valid(payload) AND " +
	"((kind = '" + db.VerdictKind + "' AND json_extract(payload, '$.verdict') = '" + db.VerdictOK + "') OR " +
	"(kind = 'task_turn_pop' AND COALESCE(json_extract(payload, '$.comment'), 0) != 0 AND " +
	"(json_extract(payload, '$.agent') = agent OR " + readyRedoSQL + ")))"

// mapOrNil is m, or an untyped nil for a nil map, which would not read as nil.
func mapOrNil(m map[string]any) any {
	if m == nil {
		return nil
	}
	return m
}

// openWaits is the open tasks of waits, in number order.
func openWaits(waits []row) []int64 {
	on := []int64{}
	for _, w := range waits {
		if w.i("open") == 1 {
			on = append(on, w.i("task"))
		}
	}
	slices.Sort(on)
	return on
}

// blockReason is the block_reason of a task blockedBy holds, nil when nothing does.
func blockReason(waits []row) any {
	blockedBy := openWaits(waits)
	if len(blockedBy) == 0 {
		return nil
	}
	var discarded []int64
	for _, wait := range waits {
		if wait.i("discarded") == 1 {
			discarded = append(discarded, wait.i("task"))
		}
	}
	reason := "waiting on " + tids(blockedBy)
	if len(discarded) > 0 {
		reason += "; " + tids(discarded) + " was discarded"
	}
	return reason
}

// lookOf is what the web's look() reads of a task another one lists (a sub-task, a blocker), so the list draws each row's state without
// reading that task: the fields taskOf gives them, from the same facts.
func lookOf(t row, state string, b *board, f *taskFacts) map[string]any {
	waits, rec := f.waits[t.i("id")], f.holds[t.i("id")]
	waiting, _ := waitingOf(t, state, waits, rec, f)
	return map[string]any{"state": state, "waiting": mapOrNil(waiting), "hold_reason": waitLine(rec, state, b.busy(t)), "block_reason": blockReason(waits),
		"evidence": t.strOrNil("done_evidence")}
}

func tids(ids []int64) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprintf("T%d", id)
	}
	return strings.Join(out, ", ")
}

// waitingOf is the spec's Task.waiting for an open task: behind its open blockers (a child blocks its parent), else on an open request to
// the founder (on later while the founder has it put off, putOffTasks), else the cause the supervisor's sweep stored with its reason, and
// since when, unix seconds. nil when nothing waits.
func waitingOf(t row, state string, waits []row, rec map[string]any, f *taskFacts) (map[string]any, int64) {
	if state != "queued" && state != "doing" {
		return nil, 0
	}
	var on []int64
	var since int64
	for _, w := range waits {
		if w.i("open") == 1 {
			on = append(on, w.i("task"))
			if since == 0 || w.i("created_at") < since {
				since = w.i("created_at")
			}
		}
	}
	if len(on) > 0 {
		sort.Slice(on, func(i, j int) bool { return on[i] < on[j] })
		text := "blocked by " + tids(on)
		var discarded []int64
		for _, wait := range waits {
			if wait.i("discarded") == 1 {
				discarded = append(discarded, wait.i("task"))
			}
		}
		if len(discarded) > 0 {
			text += "; " + tids(discarded) + " was discarded"
		}
		return map[string]any{"on": "task", "text": text, "tasks": on, "since": ts(since)}, since
	}
	if since, asked := f.asked[t.i("id")]; asked {
		if l := f.later[t.i("id")]; l != nil {
			return map[string]any{"on": "later", "text": "later", "tasks": []int64{}, "since": ts(since), "later": l}, since
		}
		return map[string]any{"on": "founder", "text": "needs you", "tasks": []int64{}, "since": ts(since)}, since
	}
	if len(rec) == 0 {
		return nil, 0
	}
	word, since := holdCause(rec)
	waiting := map[string]any{"on": word, "text": setText(rec["why"]), "tasks": []int64{}, "since": ts(since)}
	if cause, ok := rec["cause"].(map[string]any); ok {
		waiting["cause"] = cause
	}
	return waiting, since
}

// selfTodoSQL is a request r a person sent themselves, such as the brief of a todo of their own: it asks them nothing.
const selfTodoSQL = "(r.requester = r.target)"

// holdCause is a hold record's cause and since when, unix seconds.
func holdCause(rec map[string]any) (string, int64) {
	cause, _ := rec["on"].(string)
	if cause == "" {
		cause = "owner" // kept before the sweep stored a cause
	}
	since, _ := recInt(rec["since"])
	return cause, since
}

// recInt is a whole number of a decoded record.
func recInt(v any) (int64, bool) {
	n, ok := v.(interface{ Int64() (int64, error) })
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}

// taskMismatch is where a task's state and its delivery disagree, or nil.
func taskMismatch(t row, state string) any {
	if state == "done" || state == "discarded" {
		return nil
	}
	sent := t.set("sent_at")
	if t.str("queued_by") == "" && sent {
		return "draft with work out - its opener has not queued it"
	}
	if state == "queued" && !sent && !actor.IsPerson(actingOf(t)) {
		return "approved, but no request is out"
	}
	return nil
}

// waitLine is what shows beside a waiting task: the reason the sweep recorded for it and how long it has stood. A queued task nothing has
// recorded a reason for names the other task its acting agent is on, or says it is not looked at yet when there is none.
func waitLine(rec map[string]any, state, busy string) any {
	if state != "queued" && state != "doing" {
		return nil
	}
	if len(rec) == 0 {
		switch {
		case state != "queued":
			return nil
		case busy != "":
			return "waiting: " + busy + "; starts when it finishes"
		}
		return "waiting: the daemon has not looked at it yet - it does on its next tick"
	}
	since, ok := recInt(rec["since"])
	if !ok {
		since = time.Now().Unix()
	}
	secs := max(time.Now().Unix()-since, 0)
	return fmt.Sprintf("waiting: %s (for %s)", setText(rec["why"]), ago(secs))
}

// ago is a duration in the largest unit that still says something: seconds under two minutes, minutes under an hour and a half, hours under a day, then days and hours.
func ago(secs int64) string {
	switch {
	case secs < 120:
		return fmt.Sprintf("%ds", secs)
	case secs < 5400:
		return fmt.Sprintf("%dm", secs/60)
	case secs < 86400:
		return fmt.Sprintf("%dh", secs/3600)
	}
	return span(secs)
}

// span is a long time as days and hours.
func span(secs int64) string { return fmt.Sprintf("%dd%dh", secs/86400, secs%86400/3600) }

// Tasks is the spec's Task of each of the tasks by id, as the board shows them now, without their bodies (the shape of tasks.list and
// task.get); a task that is gone is left out. The board is read once for all of them, which is what a change event carries. Its
// spent_usd is null: the calls it sums change every tick, and that is no change to the task.
func (e *Env) Tasks(ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	b, err := e.loadBoardOf(ids)
	if err != nil {
		return nil, err
	}
	rows, err := query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id IN ("+sqltext.Marks(len(ids))+")", db.Args(ids)...)
	if err != nil {
		return nil, err
	}
	f, err := e.factsOf(rows, true)
	if err != nil {
		return nil, err
	}
	for _, t := range rows {
		if out[t.i("id")], err = e.taskOf(t, b.state(t), b, f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (e *Env) taskGet(c *rpc.Conn, params map[string]any) (any, error) {
	tid, err := optInt(params, "task")
	if err != nil || tid == nil {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	t, err := queryOne(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id = ?", *tid)
	if err != nil {
		return nil, err
	}
	if t == nil {
		nf := rpc.NotFoundError(fmt.Sprintf("no task T%d", *tid))
		nf.Data = map[string]any{"what": "task", "id": *tid}
		return nil, nf
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	f, err := e.factsOf([]row{t}, true)
	if err != nil {
		return nil, err
	}
	task, err := e.taskOf(t, b.state(t), b, f)
	if err != nil {
		return nil, err
	}
	first, err := e.firstRequest(*tid)
	if err != nil {
		return nil, err
	}
	task["body"] = first.str("body")
	if st := b.state(t); st != "done" && st != "discarded" {
		todos, err := e.openTodos([]row{t})
		if err != nil {
			return nil, err
		}
		if todo, ok := todos[*tid]; ok {
			task["todo"] = todo.wire()
		}
	}
	task["turns"] = turnsJSON(f.turns[*tid], f.turnEvs[*tid], true)
	images, agent := attachments.New(e.Home), c != nil && c.Caller.Role == "agent"
	if agent {
		noUnread(task)
	}
	parts := func(text string) []any { return images.Parts(text, agent) }
	// The brief is the first request with the images and path refs it was sent with.
	brief := images.MessageText(e.DB, first.i("id"), first.str("body"))
	task["body"] = brief
	if p := parts(brief); p != nil {
		task["body_parts"] = p
	}
	if err := e.taskResultOf(*tid, task); err != nil {
		return nil, err
	}
	if task["review"], err = e.reviewOf(*tid); err != nil {
		return nil, err
	}
	spent, err := e.usageEnv().TaskSpend(e.DB, []int64{*tid})
	if err != nil {
		return nil, err
	}
	task["spend"] = nil
	if s := spent[*tid]; s != nil {
		task["spent_usd"] = s.USD
		task["spend"] = map[string]any{"usd": s.USD, "minutes": s.Minutes, "by_agent": s.ByAgent, "by_model": s.ByModel, "unpriced_tokens": s.UnpricedTokens}
	}
	reqs, err := query(e.DB, "SELECT r.* FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? ORDER BY r.id", *tid)
	if err != nil {
		return nil, err
	}
	deliveries := []any{}
	for _, r := range reqs {
		at := r["delivered_at"]
		if r.i("delivered_at") == 0 {
			at = r["ts"]
		}
		how := r.str("kind")
		if how == "" {
			how = "request"
		}
		deliveries = append(deliveries, map[string]any{"at": ts(at), "how": how, "outcome": r.str("state")})
	}
	task["deliveries"] = deliveries
	events, err := query(e.DB, taskEventsSQL, *tid)
	if err != nil {
		return nil, err
	}
	evs := []any{}
	for _, ev := range events {
		kind := "agent"
		if actor.IsPerson(ev.str("agent")) {
			kind = "user"
		}
		data := decodeObject(ev.str("payload"))
		evs = append(evs, map[string]any{
			"topic": "tasks", "type": ev.str("kind"), "at": ts(ev["ts"]),
			"actor": map[string]any{"kind": kind, "name": ev.str("agent")}, "agent": t.str("owner"), "title": nil,
			"target": map[string]any{"screen": "tasks", "id": fmt.Sprint(*tid)}, "data": data})
	}
	task["events"] = evs
	comments, err := query(e.DB, "SELECT m.*, "+db.LaterOpenSQL("m")+" AS later_open FROM task_comments m WHERE m.task_id = ? ORDER BY m.id", *tid)
	if err != nil {
		return nil, err
	}
	var hide tempTalk // a person's view leaves out the talk between an agent and its own temps
	if !agent {
		if hide, err = e.tempTalk(); err != nil {
			return nil, err
		}
		if comments, err = e.withoutTempTalk(comments); err != nil {
			return nil, err
		}
	}
	ms := make([]any, len(comments))
	for i, m := range comments {
		if ms[i], err = commentJSON(e.DB, m, parts, images, agent); err != nil {
			return nil, err
		}
	}
	task["comments"] = ms
	if task["timeline"], err = e.taskTimeline(*tid, t.i("from_request"), comments, reqs, parts, hide); err != nil {
		return nil, err
	}
	blockers, err := e.blockers(*tid)
	if err != nil {
		return nil, err
	}
	kids, err := query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE parent_task = ? ORDER BY id", *tid)
	if err != nil {
		return nil, err
	}
	looks, err := e.factsOf(append(slices.Clone(blockers), kids...), false)
	if err != nil {
		return nil, err
	}
	bs := []any{}
	for _, bl := range blockers {
		item := lookOf(bl, b.state(bl), b, looks)
		item["task"], item["owner"], item["title"] = bl.i("id"), bl.str("owner"), bl.str("title")
		item["reason"] = fmt.Sprintf("T%d (%s) %s", bl.i("id"), actingOf(bl), bl.str("title"))
		bs = append(bs, item)
	}
	task["blockers"] = bs
	if task["gates"], err = e.openedGates(*tid); err != nil {
		return nil, err
	}
	ids := []int64{*tid}
	for _, k := range kids {
		ids = append(ids, k.i("id"))
	}
	notes, err := db.ReleaseNotes(e.DB, ids)
	if err != nil {
		return nil, err
	}
	task["release_notes"] = releaseNotes(notes[*tid])
	cs, subs := []any{}, []any{}
	for _, k := range kids {
		cs = append(cs, k.i("id"))
		item := lookOf(k, b.state(k), b, looks)
		item["id"], item["title"], item["owner"] = k.i("id"), k.str("title"), k.str("owner")
		item["done"], item["release_notes"] = ts(k["done_at"]), releaseNotes(notes[k.i("id")])
		if item["review"], err = e.reviewOf(k.i("id")); err != nil {
			return nil, err
		}
		subs = append(subs, item)
	}
	task["children"], task["subtasks"] = cs, subs
	if err := e.linesOf(*tid, task, subs); err != nil {
		return nil, err
	}
	task["merged_into"], task["parent_title"] = t.intOrNil("merged_into"), nil
	device := f.devices[*tid]
	if device == "" {
		task["device"] = nil
	} else {
		task["device"] = device
	}
	if t.set("parent_task") {
		if p, err := queryOne(e.DB, "SELECT title FROM tasks WHERE id = ?", t.i("parent_task")); err != nil {
			return nil, err
		} else if p != nil {
			task["parent_title"] = p.str("title")
		}
	}
	hands, err := query(e.DB, "SELECT ts, payload FROM events WHERE kind = 'task_handoff' AND "+eventTask+" = ? ORDER BY id", *tid)
	if err != nil {
		return nil, err
	}
	hs := []any{}
	for _, h := range hands {
		p := decodeObject(h.str("payload"))
		note := p["note"]
		if note == nil {
			note = ""
		}
		hs = append(hs, map[string]any{"at": ts(h["ts"]), "from": p["from"], "to": p["to"], "note": note})
	}
	task["handoffs"] = hs
	edits, err := query(e.DB, "SELECT ts, agent, payload FROM events WHERE kind = 'edit_task' AND "+eventTask+" = ? ORDER BY id", *tid)
	if err != nil {
		return nil, err
	}
	as := []any{} // every change of who works the task (the owner column) or who answers for it (the reporter), by an edit
	for _, ed := range edits {
		p := decodeObject(ed.str("payload"))
		for _, f := range [][2]string{{"owner", "assignee"}, {"reporter", "owner"}} {
			if c, ok := p[f[0]].(map[string]any); ok {
				as = append(as, map[string]any{"at": ts(ed["ts"]), "by": ed.str("agent"), "what": f[1], "from": c["old"], "to": c["new"]})
			}
		}
	}
	task["assignments"] = as
	if pictures := taskImages(images, task); pictures != nil {
		task["attachments"] = pictures
	}
	return task, nil
}

func releaseNotes(notes []gitrun.ReleaseNote) []any {
	out := make([]any, len(notes))
	for i, n := range notes {
		out[i] = map[string]any{"kind": n.Kind, "sentence": n.Sentence}
	}
	return out
}

// taskResultOf adds what the task's end kept (its commit and screenshots) and whether it was opened as a ui task.
func (e *Env) taskResultOf(tid int64, task map[string]any) error {
	res, err := taskresult.Get(e.DB, tid)
	if err != nil {
		return err
	}
	if !res.Empty() {
		out := map[string]any{}
		if res.Commit != "" {
			out["commit"], out["branch"], out["landed"] = res.Commit, res.Branch, res.Landed
		}
		shots := make([]any, len(res.Shots))
		for i, s := range res.Shots {
			shots[i] = map[string]any{"n": s.N, "bytes": s.Bytes}
		}
		out["shots"] = shots
		task["result"] = out
	}
	ui, err := taskresult.IsUI(e.DB, tid)
	if err != nil {
		return err
	}
	if ui {
		task["ui"] = true
	}
	return nil
}

// commentTo is the person a comment is written to: the one its leading mention names (addr.Lead); "" for a comment that opens with no
// person.
func commentTo(body string) string {
	if to := addr.Lead(body); actor.IsPerson(to) {
		return to
	}
	return ""
}

func commentJSON(q db.Q, m row, parts func(string) []any, store *attachments.Store, withPath bool) (map[string]any, error) {
	var edited any
	if m.set("edited_at") {
		edited = ts(m["edited_at"])
	}
	comment := map[string]any{"id": m.i("id"), "task": m.i("task_id"), "author": m.str("author"),
		"at": ts(m["created_at"]), "text": m.str("body"), "edited_at": edited, "reply_to": nil}
	if m.set("reply_to") {
		comment["reply_to"] = m.i("reply_to")
	}
	if m.set("revises") {
		comment["revises"] = m.i("revises")
	}
	if to := commentTo(m.str("body")); to != "" {
		comment["to"] = to
	}
	if m.set("later") {
		comment["later"], comment["later_open"] = m.str("later"), m.i("later_open") == 1
	}
	if m.set("page") {
		comment["page"] = map[string]any{"agent": m.str("page"), "source": "browser"}
	}
	if p := parts(m.str("body")); p != nil {
		comment["parts"] = p
	}
	if actor.IsPerson(m.str("author")) {
		readers, err := commentReaders(q, m.i("id"))
		if err != nil {
			return nil, err
		}
		if len(readers) > 0 {
			comment["readers"] = readers
		}
	}
	infos, err := attachments.CommentFiles(q, m.i("id"))
	if err != nil {
		return nil, err
	}
	if len(infos) > 0 {
		files := make([]any, len(infos))
		for i, in := range infos {
			files[i] = store.FileMap(in, withPath)
		}
		comment["files"] = files
	}
	return comment, nil
}

// commentReaders is where the tell of comment mid stands for each reader it reached or may yet: read (with when), held for the reader's next digest
// (since when), or sent and not yet read (when it was sent). A tell typed at once counts as read when it landed in the agent's session;
// a held one when the agent opens it with hl read (MarkReadBy). A tell the task's later move sent on from one that reached its reader is not
// whom the comment went to, and is left out.
func commentReaders(q db.Q, mid int64) ([]any, error) {
	rows, err := query(q, "SELECT t.reader, t.request_id, r.read_at, r.delivered_at, r.typed_at, r.landed_at, r.send_now, r.notice, "+
		db.NeverReached("r.")+" AS never, "+db.ResentFrom("t.request_id")+" AS resent_from, t.rowid AS told "+
		"FROM comment_tells t JOIN requests r ON r.id = t.request_id WHERE t.comment_id = ? ORDER BY t.rowid", mid)
	if err != nil {
		return nil, err
	}
	var out []any
	covered := map[int64]bool{} // the tells that reached their reader, or were sent on from one that did
	for _, r := range rows {
		if covered[r.i("resent_from")] {
			covered[r.i("request_id")] = true
			continue
		}
		if r.i("never") != 0 {
			continue
		}
		covered[r.i("request_id")] = true
		one := map[string]any{"agent": r.str("reader"), "request": r.i("request_id"), "at": nil}
		switch {
		case r.set("read_at"):
			one["state"], one["at"] = "read", ts(r["read_at"])
		case r.i("notice") == 2 && !r.set("delivered_at") && !r.set("send_now"):
			one["state"], one["at"] = "held", ts(r["landed_at"])
			one["minutes"] = 1 // a digest long due: no comment is held any more
		case r.i("notice") != 2 && r.set("landed_at"): // a tell typed at once: its text is in the agent's session
			one["state"], one["at"] = "read", ts(r["landed_at"])
		default:
			one["state"] = "sent"
			for _, k := range []string{"delivered_at", "typed_at", "landed_at"} {
				if r.set(k) {
					one["at"] = ts(r[k])
					break
				}
			}
		}
		out = append(out, one)
	}
	return out, nil
}

// taskActing and taskActingT are the acting column (db.ActingSQL) of a tasks row read whole, unaliased or as t.
var (
	taskActing  = actingSQL + " AS acting"
	taskActingT = db.ActingSQL("t") + " AS acting"
	actingSQL   = db.ActingSQL("tasks") // who acts on a tasks row, as an expression
	actingSQLc  = db.ActingSQL("c")
)

// actingOf is who acts on task row t now: its acting column, else its owner for a row read without one.
func actingOf(t row) string {
	if a := t.str("acting"); a != "" {
		return a
	}
	return t.str("owner")
}

// shownActing is whose turn task row t shows: an agent's draft with no turn is delivered to no one, so it shows the agent its opener's word
// reaches (a person's comment on it is told there); any other task, who acts on it.
func (e *Env) shownActing(t row, state string, f *taskFacts) string {
	opener := t.str("reporter")
	if opener == "" {
		opener = t.str("opened_by")
	}
	if k, _, ok := actor.Parse(opener); state == "draft" && actingOf(t) == t.str("owner") && !actor.IsPerson(t.str("owner")) && ok && k == actor.Agent {
		if a, err := f.reachOf(e, opener); err == nil {
			return a
		}
	}
	return actingOf(t)
}

// turnsJSON is Task.turns: the turns on a task, bottom first, from its push and ask events, oldest first. Each says when its ask was last
// rewritten (edited); with history, also the texts it replaced (earlier), which only task.get carries.
func turnsJSON(turns []db.Turn, evs []row, history bool) []any {
	// a turn's asks are its push, then each rewrite, in event order: the events since that agent's last push on the task
	out := make([]any, len(turns))
	for i, u := range turns {
		var onPass, evidence, edited any
		if u.OnPass != "" {
			onPass, evidence = u.OnPass, u.Evidence
		}
		if u.OnPass == db.TurnOnPassFinish {
			evidence = nil
			if held := taskwrites.HeldEvidence(u.Evidence); held != "" {
				evidence = held
			}
		}
		earlier, at := []any{}, ts(u.Since)
		for _, ev := range evs {
			p := decodeObject(ev.str("payload"))
			switch {
			case ev.str("kind") == "task_turn_push" && p["to"] == u.Agent:
				earlier, at, edited = []any{}, ts(ev["ts"]), nil
			case ev.str("kind") == "task_turn_ask" && p["agent"] == u.Agent:
				earlier = append(earlier, map[string]any{"ask": p["from"], "at": at})
				at, edited = ts(ev["ts"]), ts(ev["ts"])
			}
		}
		var comment any
		if u.Comment != 0 {
			comment = u.Comment
		}
		turn := map[string]any{"agent": u.Agent, "ask": u.Ask, "by": u.By, "since": ts(u.Since), "on_pass": onPass, "evidence": evidence, "edited": edited,
			"comment": comment}
		if history {
			turn["earlier"] = earlier
		}
		out[i] = turn
	}
	return out
}
