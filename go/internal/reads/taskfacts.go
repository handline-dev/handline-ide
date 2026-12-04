package reads

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

// taskFacts is what taskOf reads of a task beyond its row, for a set of tasks at once: each fact is one query over all of them, so a
// list of many tasks costs the reads of one.
type taskFacts struct {
	waits    map[int64][]row          // waitsOf
	holds    map[int64]map[string]any // holdRec
	notices  map[int64]db.Notices     // the clock's overrun notices
	kids     map[int64]bool           // has an open child: read for a task whose clock runs
	founders map[int64]bool           // a request from the founder is linked (askerOf)
	reqs     map[int64][]row          // the linked requests, with touched
	names    map[string]string        // each linked request's msg name, by ref
	turns    map[int64][]db.Turn      // the stack, bottom first
	turnEvs  map[int64][]row          // the push and ask events of the tasks with turns
	asked    map[int64]int64          // an open question to the founder, since when (personAsked)
	tags     map[int64][]string       // sorted
	unread   map[int64]unread         // nil when the caller reads none
	decided  map[int64]any            // decidedOf
	discards map[int64]map[string]any // the newest discard event's payload
	reaches  map[string]string        // paths.Reaches, read on first use per opener
}

// factsOf reads the facts of tasks ts; withUnread reads the person's unread comments too.
func (e *Env) factsOf(ts []row, withUnread bool) (*taskFacts, error) {
	f := &taskFacts{reaches: map[string]string{}}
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
	if f.waits, err = e.waitsIn(ids); err != nil {
		return nil, err
	}
	if f.holds, err = e.holdsIn(ids); err != nil {
		return nil, err
	}
	if f.notices, err = db.TimeoutNoticesOf(e.DB, open); err != nil {
		return nil, err
	}
	if f.kids, err = idSet(e.DB, "SELECT DISTINCT parent_task AS id FROM tasks WHERE parent_task IN ("+placeholders(len(timed))+") AND "+db.OpenSQL, timed); err != nil { // as db.OpenChildTasks
		return nil, err
	}
	if f.founders, err = idSet(e.DB, "SELECT DISTINCT l.task_id AS id FROM task_requests l JOIN requests r ON r.id = l.request_id "+
		"WHERE l.task_id IN ("+placeholders(len(ids))+") AND +r.requester = '"+actor.OwnerKey+"'", ids); err != nil { // + as in askerSQL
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
	if f.asked, err = e.askedIn(open, actor.OwnerKey); err != nil {
		return nil, err
	}
	if f.tags, err = e.tagsIn(ids); err != nil {
		return nil, err
	}
	if withUnread {
		if f.unread, err = e.unreadBy("AND m.task_id IN ("+placeholders(len(ids))+")", db.Args(ids)...); err != nil {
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
func idSet(q db.Q, sql string, ids []int64) (map[int64]bool, error) {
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
	rows, err := query(e.DB, "SELECT b.task_id AS waiter, b.blocks_on AS task, b.created_at, t.discarded_by IS NULL AND t.done_evidence IS NULL AS open "+
		"FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on WHERE b.task_id IN ("+placeholders(len(ids))+") ORDER BY b.task_id, b.created_at, b.blocks_on",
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
	rows, err := query(e.DB, "SELECT name, value FROM meta WHERE name IN ("+placeholders(len(ids))+")", names...)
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
		"FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id IN ("+placeholders(len(ids))+") ORDER BY l.task_id, r.id", db.Args(ids)...)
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
		eventTask+" IN ("+placeholders(len(ids))+") ORDER BY id", db.Args(ids)...)
	return byTask(rows, "task"), err
}

// tagsIn is each task's tags, sorted; a task with none is absent.
func (e *Env) tagsIn(ids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := query(e.DB, "SELECT task_id, tag FROM task_tags WHERE task_id IN ("+placeholders(len(ids))+") ORDER BY task_id, tag", db.Args(ids)...)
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
		placeholders(len(ids))+") ORDER BY id", db.Args(ids)...)
	for _, r := range rows {
		out[r.i("task")] = decodeObject(r.str("payload")) // the newest is read last
	}
	return out, err
}

// askedIn is personAsked of each task: since when a question is open to person on it; a task with none is absent.
func (e *Env) askedIn(ids []int64, person string) (map[int64]int64, error) {
	out := map[int64]int64{}
	if len(ids) == 0 {
		return out, nil
	}
	tops, err := query(e.DB, "SELECT task_id, agent, since FROM task_turns u WHERE task_id IN ("+placeholders(len(ids))+
		") AND pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = u.task_id)", db.Args(ids)...)
	if err != nil {
		return nil, err
	}
	for _, t := range tops {
		if t.str("agent") == person {
			out[t.i("task_id")] = t.i("since")
		}
	}
	// CROSS JOIN reads the tasks' few links first; left to plan, sqlite walks every request to the person for each task.
	asks, err := query(e.DB, "SELECT l.task_id, MIN(r.ts) AS since FROM task_requests l CROSS JOIN requests r ON l.request_id = r.id "+
		"WHERE l.task_id IN ("+placeholders(len(ids))+") AND r.target = ? AND "+founderOpen+" AND NOT "+selfTodoSQL+" AND COALESCE(r.kind, '') != 'say' "+
		"GROUP BY l.task_id", append(db.Args(ids), person)...)
	for _, a := range asks {
		if _, top := out[a.i("task_id")]; !top && a.set("since") {
			out[a.i("task_id")] = a.i("since")
		}
	}
	return out, err
}

// decidedIn is decidedOf of each task; a task the founder decided nothing on is absent.
func (e *Env) decidedIn(ids []int64) (map[int64]any, error) {
	out := map[int64]any{}
	if len(ids) == 0 {
		return out, nil
	}
	pops, err := query(e.DB, "SELECT id, ts, "+eventTask+" AS task, (SELECT body FROM task_comments WHERE id = json_extract(payload, '$.comment')) AS answer "+
		"FROM events WHERE kind = 'task_turn_pop' AND "+eventTask+" IN ("+placeholders(len(ids))+") AND +agent = ? AND "+decisionSQL+" ORDER BY id", // + keeps the
		// planner on the task's events, not every event of the founder's
		append(db.Args(ids), actor.OwnerKey)...)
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
	pushes, err := query(e.DB, "SELECT id, "+eventTask+" AS task, json_extract(payload, '$.ask') AS ask, (SELECT body FROM task_comments WHERE id = "+
		"json_extract(payload, '$.comment')) AS comment_body FROM events WHERE kind IN ('task_turn_push', 'task_turn_ask') AND "+eventTask+" IN ("+
		placeholders(len(popped))+") AND ? IN (json_extract(payload, '$.to'), json_extract(payload, '$.agent')) ORDER BY id", append(db.Args(popped), actor.OwnerKey)...)
	if err != nil {
		return nil, err
	}
	asked := map[int64]row{} // the newest push or ask before each task's decision
	for _, p := range pushes {
		if p.i("id") < last[p.i("task")].i("id") {
			asked[p.i("task")] = p
		}
	}
	for id, pop := range last {
		ask := ""
		if push := asked[id]; push != nil {
			if ask = push.str("ask"); ask == "" {
				ask = push.str("comment_body")
			}
		}
		out[id] = decision(pop, ask)
	}
	return out, nil
}
