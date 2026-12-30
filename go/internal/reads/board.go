package reads

import (
	"sort"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// asksSQL is db.Asks over a requests row r: work still being asked for.
const asksSQL = "(r.state = 'queued' OR (r.state = 'landed' AND r.kind = 'task' AND r.queue_order IS NOT NULL))"

// taskBoard is task.board: the open tasks the caller works or answers for (mine), each with who holds it now. The founder's board is the
// tasks assigned to it, unless it asks for everyone's.
func (e *Env) taskBoard(c *rpc.Conn, params map[string]any) (any, error) {
	everyone, err := rpc.OptBool(params, "everyone")
	if err != nil {
		return nil, err
	}
	me := c.Caller.Actor()
	// In SQL, before any per-task read: a task the caller acts on, or, on an agent's board, one it answers to someone for.
	q, args := "SELECT *, "+taskActing+" FROM tasks WHERE "+openTask, []any{}
	switch {
	case everyone:
	case actor.IsPerson(me):
		q, args = q+" AND "+actingSQL+" = ?", []any{me}
	default:
		q, args = q+" AND ("+actingSQL+" = ? OR "+askerSQL+" = ?)", []any{me, me}
	}
	open, err := query(e.DB, q+" ORDER BY priority, id", args...)
	if err != nil {
		return nil, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	f, err := e.factsOf(open, true)
	if err != nil {
		return nil, err
	}
	mine := []any{}
	for _, t := range open {
		task, err := e.taskOf(t, b.state(t), b, f)
		if err != nil {
			return nil, err
		}
		now, err := e.heldBy(t.i("id"), me, b.blocked[t.i("id")])
		if err != nil {
			return nil, err
		}
		var holder any
		if agents := now["agents"].([]any); len(agents) > 0 {
			holder = agents[0]
		}
		mine = append(mine, map[string]any{"task": task, "holder": holder, "now": now})
	}
	return map[string]any{"mine": mine}, nil
}

// heldBy is TaskBoardRow.now for task tid, as caller me reads it; blocked is whether the board knows of an open blocker.
func (e *Env) heldBy(tid int64, me string, blocked bool) (map[string]any, error) {
	now := func(kind string, agents []string, tasks []int64) map[string]any {
		a, t := []any{}, []any{}
		for _, x := range agents {
			a = append(a, x)
		}
		for _, x := range tasks {
			t = append(t, x)
		}
		return map[string]any{"kind": kind, "agents": a, "tasks": t}
	}
	if blocked {
		blockers, err := e.blockers(tid)
		if err != nil {
			return nil, err
		}
		var ids []int64
		for _, b := range blockers {
			ids = append(ids, b.i("id"))
		}
		return now("waiting", nil, ids), nil
	}
	targets := func(q sqltext.SQL, args ...any) ([]string, error) {
		rows, err := query(e.DB, q, args...)
		if err != nil {
			return nil, err
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.str("target"))
		}
		sort.Strings(out)
		return out, nil
	}
	held, err := targets("WITH asked AS MATERIALIZED (SELECT r.target FROM task_requests l CROSS JOIN requests r ON l.request_id = r.id WHERE l.task_id = ? AND "+asksSQL+") "+
		"SELECT DISTINCT target FROM asked", tid)
	if err != nil {
		return nil, err
	}
	if len(held) > 0 {
		return now("held", held, nil), nil
	}
	const childHolds = "EXISTS (SELECT 1 FROM tasks p WHERE p.id=c.parent_task AND (p.own_part IS NULL OR EXISTS (SELECT 1 FROM task_blocks b WHERE b.task_id=p.id AND b.blocks_on=c.id)))"
	kids, err := targets("WITH asked AS MATERIALIZED (SELECT r.target FROM requests r JOIN task_requests l ON l.request_id = r.id JOIN tasks c ON c.id = l.task_id "+
		"WHERE c.parent_task = ? AND "+openTask+" AND "+asksSQL+" AND "+childHolds+") SELECT DISTINCT target FROM asked", tid)
	if err != nil {
		return nil, err
	}
	if len(kids) > 0 {
		return now("sub_task", kids, nil), nil
	}
	holds, err := query(e.DB, "SELECT c.id, c.owner, "+actingSQLc+" AS acting FROM tasks c WHERE c.parent_task = ? AND "+openTask+" AND "+childHolds+" AND EXISTS (SELECT 1 FROM task_requests a "+
		"JOIN task_requests p ON p.request_id = a.request_id WHERE a.task_id = c.id AND p.task_id = ?) ORDER BY c.priority, c.id", tid, tid)
	if err != nil {
		return nil, err
	}
	if len(holds) > 0 {
		var agents []string
		var ids []int64
		for _, h := range holds {
			agents, ids = append(agents, actingOf(h)), append(ids, h.i("id"))
		}
		return now("held_as_sub_task", agents, ids), nil
	}
	if own, err := queryOne(e.DB, "SELECT owner, "+taskActing+" FROM tasks WHERE id = ?", tid); err != nil {
		return nil, err
	} else if own != nil && actor.IsPerson(own.str("owner")) && actingOf(own) == own.str("owner") { // a person's todo nobody else acts on
		return now("held", []string{own.str("owner")}, nil), nil
	}
	linked, err := query(e.DB, "SELECT r.state, r.target, r.kind, r.id FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? ORDER BY r.id DESC", tid)
	if err != nil {
		return nil, err
	}
	for _, r := range linked {
		if newsToPerson(r) { // a say to a person about the task delivers nothing
			continue
		}
		if r.str("state") == "landed" && r.str("target") != me && !actor.IsPerson(r.str("target")) {
			return now("result_in", nil, nil), nil
		}
		break
	}
	return now("nobody", nil, nil), nil
}

// newsToPerson is a linked request that is a say to a person (task.new's say, an answer on a task): it tells them, it asks or delivers
// nothing.
func newsToPerson(r row) bool { return r.str("kind") == "say" && actor.IsPerson(r.str("target")) }
