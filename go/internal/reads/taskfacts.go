package reads

import (
	"fmt"
	"strconv"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
)

// taskFacts is what taskOf reads of a task beyond its row, for a set of tasks at once: each fact is one query over all of them, so a
// list of many tasks costs the reads of one.
type taskFacts struct {
	waits       map[int64][]row          // waitsOf
	holds       map[int64]map[string]any // holdRec
	notices     map[int64]db.Notices     // the clock's overrun notices
	kids        map[int64]bool           // has an open child: read for a task whose clock runs
	founders    map[int64]string         // the sender of the first request a person sent that is linked (askerFrom)
	origins     map[int64]string         // the person whose message made it a request (requestedBy)
	reqs        map[int64][]row          // the linked requests, with touched
	names       map[string]string        // each linked request's msg name, by ref
	turns       map[int64][]db.Turn      // the stack, bottom first
	turnEvs     map[int64][]row          // the push and ask events of the tasks with turns
	asked       map[int64]int64          // an open question to the founder, since when (personAsked)
	later       map[int64]map[string]any // the tasks put off, with their Later (putOffTasks), read when one is asked
	tags        map[int64][]string       // sorted
	unread      map[int64]unread         // nil when the caller reads none
	decided     map[int64]any            // decidedOf
	discards    map[int64]map[string]any // the newest discard event's payload
	reaches     map[string]string        // paths.Reaches, read on first use per opener
	runOwners   map[string]string        // holder's person, read on first use
	moveActions map[string]actions.Row   // latest visible move by task subject
	devices     map[int64]string         // kept device or current session device
}

// factsOf reads the facts of tasks ts; withUnread reads the person's unread comments too.
func (e *Env) factsOf(ts []row, withUnread bool) (*taskFacts, error) {
	f := &taskFacts{reaches: map[string]string{}, runOwners: map[string]string{}}
	ids, open, timed, gone := make([]int64, len(ts)), []int64{}, []int64{}, []int64{}
	for i, t := range ts {
		ids[i] = t.i("id")
		switch {
		case t.str("discarded_by") != "":
			gone = append(gone, t.i("id"))
		case t.str("done_evidence") == "":
			open = append(open, t.i("id"))
			if t.set("timeout_at") {
				timed = append(timed, t.i("id"))
			}
		}
	}
	var err error
	if f.devices, err = db.EffectiveTaskDevices(e.DB, ids, joined.NodeIDOf(e.Home)); err != nil {
		return nil, err
	}
	subjects := make([]string, len(ids))
	for index, id := range ids {
		subjects[index] = "t" + strconv.FormatInt(id, 10)
	}
	if f.moveActions, err = actions.LastFor(e.DB, actions.KindTaskMove, subjects); err != nil {
		return nil, err
	}
	if f.waits, err = e.waitsIn(ids); err != nil {
		return nil, err
	}
	if f.holds, err = e.holdsIn(ids); err != nil {
		return nil, err
	}
	if f.notices, err = db.TimeoutNoticesOf(e.DB, open); err != nil {
		return nil, err
	}
	if f.kids, err = idSet(e.DB, "SELECT DISTINCT parent_task AS id FROM tasks WHERE parent_task IN ("+sqltext.Marks(len(timed))+") AND "+db.OpenSQL+" AND parent_task IN (SELECT id FROM tasks WHERE own_part IS NULL)", timed); err != nil { // as db.ImplicitChildWaits
		return nil, err
	}
	if f.founders, err = e.personsIn(ids); err != nil {
		return nil, err
	}
	if f.origins, err = e.originsIn(ids); err != nil {
		return nil, err
	}
	if err = f.readRequests(e, ids); err != nil {
		return nil, err
	}
	if f.turns, err = db.TurnsOf(e.DB, ids); err != nil {
		return nil, err
	}
	if f.turnEvs, err = e.turnEventsIn(f.turns); err != nil {
		return nil, err
	}
	if f.asked, err = e.askedIn(open, e.person()); err != nil {
		return nil, err
	}
	if len(f.asked) > 0 {
		if f.later, err = e.putOffTasks(); err != nil {
			return nil, err
		}
	}
	if f.tags, err = e.tagsIn(ids); err != nil {
		return nil, err
	}
	if withUnread {
		if f.unread, err = e.unreadBy("AND m.task_id IN ("+sqltext.Marks(len(ids))+")", db.Args(ids)...); err != nil {
			return nil, err
		}
	}
	if f.decided, err = e.decidedIn(ids); err != nil {
		return nil, err
	}
	if f.discards, err = e.discardsIn(gone); err != nil {
		return nil, err
	}
	return f, nil
}

// reachOf is paths.Reaches of opener, read once per facts.
func (f *taskFacts) reachOf(e *Env, opener string) (string, error) {
	if a, ok := f.reaches[opener]; ok {
		return a, nil
	}
	a, err := paths.Reaches(e.DB, opener)
	if err == nil {
		f.reaches[opener] = a
	}
	return a, err
}

// idSet is the ids the query answers, as a set; ids are its IN list, and none asks nothing.
func idSet(q db.Q, sql sqltext.SQL, ids []int64) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := query(q, sql, db.Args(ids)...)
	for _, r := range rows {
		out[r.i("id")] = true
	}
	return out, err
}

// byTask groups rows by their column col, in the order read.
func byTask(rows []row, col string) map[int64][]row {
	out := map[int64][]row{}
	for _, r := range rows {
		out[r.i(col)] = append(out[r.i(col)], r)
	}
	return out
}

// waitsIn is waitsOf of each task.
func (e *Env) waitsIn(ids []int64) (map[int64][]row, error) {
	if len(ids) == 0 {
		return map[int64][]row{}, nil
	}
	rows, err := query(e.DB, "SELECT b.task_id AS waiter, b.blocks_on AS task, b.created_at, "+db.BlockingSQL("t")+" AS open, t.discarded_by IS NOT NULL AS discarded "+
		"FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on WHERE b.task_id IN ("+sqltext.Marks(len(ids))+") ORDER BY b.task_id, b.created_at, b.blocks_on",
		db.Args(ids)...)
	return byTask(rows, "waiter"), err
}

// holdsIn is holdRec of each task; a task with none is absent.
func (e *Env) holdsIn(ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	names := make([]any, len(ids))
	for i, id := range ids {
		names[i] = holdName(id)
	}
	rows, err := query(e.DB, "SELECT name, value FROM meta WHERE name IN ("+sqltext.Marks(len(ids))+")", names...)
	for _, r := range rows {
		var id int64
		if _, err := fmt.Sscanf(r.str("name"), "taskhold:%d", &id); err == nil {
			out[id] = decodeObject(r.str("value"))
		}
	}
	return out, err
}

func holdName(tid int64) string { return fmt.Sprintf("taskhold:%d", tid) }

// readRequests reads the requests linked to each task, and the msg name of each.
func (f *taskFacts) readRequests(e *Env, ids []int64) error {
	f.reqs, f.names = map[int64][]row{}, map[string]string{}
	if len(ids) == 0 {
		return nil
	}
	rows, err := query(e.DB, "SELECT l.task_id AS link_task, r.*, MAX(COALESCE(r.ts, 0), COALESCE(r.state_at, 0)) AS touched "+
		"FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id IN ("+sqltext.Marks(len(ids))+") ORDER BY l.task_id, r.id", db.Args(ids)...)
	if err != nil {
		return err
	}
	f.reqs = byTask(rows, "link_task")
	refs := make([]string, len(rows))
	for i, r := range rows {
		refs[i] = r.str("ref")
	}
	f.names = db.MsgNamesOf(e.DB, refs)
	return nil
}

// turnEventsIn is the push and ask events of each task that has turns, oldest first.
func (e *Env) turnEventsIn(turns map[int64][]db.Turn) (map[int64][]row, error) {
	if len(turns) == 0 {
		return map[int64][]row{}, nil
	}
	ids := make([]int64, 0, len(turns))
	for id := range turns {
		ids = append(ids, id)
	}
	rows, err := query(e.DB, "SELECT id, ts, kind, payload, "+eventTask+" AS task FROM events WHERE kind IN ('task_turn_push', 'task_turn_ask') AND "+
		eventTask+" IN ("+sqltext.Marks(len(ids))+") ORDER BY id", db.Args(ids)...)
	return byTask(rows, "task"), err
}

// tagsIn is each task's tags, sorted; a task with none is absent.
func (e *Env) tagsIn(ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := query(e.DB, "SELECT task_id, tag FROM task_tags WHERE task_id IN ("+sqltext.Marks(len(ids))+") ORDER BY task_id, tag", db.Args(ids)...)
	for _, r := range rows {
		out[r.i("task_id")] = append(out[r.i("task_id")], r.str("tag"))
	}
	return out, err
}

// discardsIn is the payload of each discarded task's newest discard event.
func (e *Env) discardsIn(ids []int64) (map[int64]map[string]any, error) {
	out := map[int64]map[string]any{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := query(e.DB, "SELECT "+eventTask+" AS task, payload FROM events WHERE kind = 'discard_task' AND "+eventTask+" IN ("+
		sqltext.Marks(len(ids))+") ORDER BY id", db.Args(ids)...)
	for _, r := range rows {
		out[r.i("task")] = decodeObject(r.str("payload")) // the newest is read last
	}
	return out, err
}

// askedIn is personAsked of each task: since when a question is open to person on it (asksOn); a task with none is absent.
func (e *Env) askedIn(ids []int64, person string) (map[int64]int64, error) {
	asks, err := e.asksOn(ids, person)
	out := make(map[int64]int64, len(asks))
	for id, a := range asks {
		out[id] = a.since
	}
	return out, err
}

// decidedIn is decidedOf of each task; a task the person the reads are for decided nothing on is absent.
func (e *Env) decidedIn(ids []int64) (map[int64]any, error) {
	out := map[int64]any{}
	if len(ids) == 0 {
		return out, nil
	}
	pops, err := query(e.DB, "SELECT id, ts, "+eventTask+" AS task, CASE WHEN kind = '"+db.VerdictKind+"' THEN 'approved' "+
		"WHEN "+readyRedoSQL+" THEN 'sent_back' END AS verdict, (SELECT body FROM task_comments WHERE id = json_extract(payload, '$.comment')) AS answer "+
		"FROM events WHERE "+eventTask+" IN ("+sqltext.Marks(len(ids))+") AND +agent = ? AND "+decisionSQL+" ORDER BY id", // + keeps the
		// planner on the task's events, not every event of the founder's
		append(db.Args(ids), e.person())...)
	if err != nil || len(pops) == 0 {
		return out, err
	}
	last := map[int64]row{} // the newest decision of each task
	for _, p := range pops {
		last[p.i("task")] = p
	}
	popped := make([]int64, 0, len(last))
	for id := range last {
		popped = append(popped, id)
	}
	pushes, err := query(e.DB, "SELECT id, kind, agent, "+eventTask+" AS task, json_extract(payload, '$.ask') AS ask, (SELECT body FROM task_comments WHERE id = "+
		"json_extract(payload, '$.comment')) AS comment_body FROM events WHERE kind IN ('task_turn_push', 'task_turn_ask', '"+db.ReadyKind+"') AND "+eventTask+" IN ("+
		sqltext.Marks(len(popped))+") AND (kind = '"+db.ReadyKind+"' OR ? IN (json_extract(payload, '$.to'), json_extract(payload, '$.agent'))) ORDER BY id", append(db.Args(popped), e.person())...)
	if err != nil {
		return nil, err
	}
	asked := map[int64]row{} // the newest push or ask before each task's decision
	for _, p := range pushes {
		pop := last[p.i("task")]
		if p.i("id") < pop.i("id") && (p.str("kind") == db.ReadyKind) == (pop.str("verdict") != "") {
			asked[p.i("task")] = p
		}
	}
	for id, pop := range last {
		push := asked[id]
		ask := push.str("ask")
		if ask == "" {
			ask = push.str("comment_body")
		}
		decision := map[string]any{"at": ts(pop["ts"]), "ask": textsafe.Text(ask), "answer": textsafe.Text(pop.str("answer"))}
		if by := push.str("agent"); by != "" {
			decision["asked_by"] = by
		}
		if verdict := pop.str("verdict"); verdict != "" {
			decision["verdict"] = verdict
		}
		out[id] = decision
	}
	return out, nil
}
