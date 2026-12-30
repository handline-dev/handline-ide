package db

import (
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// HeadTaskBlocked is whether the head's own task is on record as waiting, on another open task (a blocker or a child
// of its own, TaskWaits) or on an ask the agent itself sent that is linked to the same task. A head with no task is never this, nor a person's answer not yet
// landed: the holder reads it now, whatever the task waits on.
func HeadTaskBlocked(q Q, agent string, head *Request) (bool, error) {
	blocked, err := HeadsTaskBlocked(q, []QueuedHead{{Agent: agent, Head: head}})
	return blocked[head.ID], err
}

// QueuedHead is a request and the agent whose queue it is in.
type QueuedHead struct {
	Agent string
	Head  *Request
}

// HeadsTaskBlocked is HeadTaskBlocked of each head, by request id, in a fixed number of statements however many heads.
func HeadsTaskBlocked(q Q, heads []QueuedHead) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(heads) == 0 {
		return out, nil
	}
	var rids, unlanded []any
	for _, h := range heads {
		rids = append(rids, h.Head.ID)
		if !h.Head.LandedAt.Valid {
			unlanded = append(unlanded, h.Head.ID)
		}
	}
	answers, err := answersAPerson(q, unlanded)
	if err != nil {
		return nil, err
	}
	tasksOf := map[int64][]int64{}
	seen := map[int64]bool{}
	var tids []any
	err = EachPair(q, "SELECT DISTINCT l.request_id, t.id FROM task_requests l JOIN tasks t ON t.id = l.task_id WHERE l.request_id IN ("+
		sqltext.Marks(len(rids))+") ORDER BY t.id", rids, func(rid, tid int64) {
		tasksOf[rid] = append(tasksOf[rid], tid)
		if !seen[tid] {
			seen[tid] = true
			tids = append(tids, tid)
		}
	})
	if err != nil || len(tids) == 0 {
		return out, err
	}
	in := sqltext.Marks(len(tids))
	waits := map[int64]bool{}
	err = EachPair(q, "SELECT b.task_id, 0 FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on WHERE b.task_id IN ("+in+
		") AND "+BlockingSQL("t")+" UNION SELECT parent_task, 0 FROM tasks WHERE parent_task IN ("+in+") AND "+OpenSQL+" AND parent_task IN (SELECT id FROM tasks WHERE own_part IS NULL)",
		append(append([]any{}, tids...), tids...), func(tid, _ int64) { waits[tid] = true })
	if err != nil {
		return nil, err
	}
	asked := map[int64][]Request{}
	rows, err := q.Query(string("SELECT l.task_id, r.id, r.requester, r.state FROM requests r JOIN task_requests l ON l.request_id = r.id "+
		"WHERE l.task_id IN ("+in+")"), tids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var r Request
		if err := rows.Scan(&tid, &r.ID, &r.Requester, &r.State); err != nil {
			return nil, err
		}
		asked[tid] = append(asked[tid], r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, h := range heads {
		if !answers[h.Head.ID] {
			out[h.Head.ID] = tasksWait(tasksOf[h.Head.ID], waits, asked, h)
		}
	}
	return out, nil
}

// tasksWait is whether one of the head's tasks waits on another open task or on an ask its agent sent, still queued.
func tasksWait(tasks []int64, waits map[int64]bool, asked map[int64][]Request, h QueuedHead) bool {
	for _, tid := range tasks {
		if waits[tid] {
			return true
		}
		for _, r := range asked[tid] {
			if r.Requester == h.Agent && r.ID != h.Head.ID && r.State == "queued" {
				return true
			}
		}
	}
	return false
}

// answersAPerson is which of requests rids are the task's return a person's own turn ending sent (a task_turn_pop of their turn): their
// answer. A request's first such event counts, and one marked PopForWait is no answer.
func answersAPerson(q Q, rids []any) (map[int64]bool, error) {
	out := map[int64]bool{}
	if len(rids) == 0 {
		return out, nil
	}
	rows, err := q.Query(string("SELECT "+eventRequest+", COALESCE(json_extract(payload, '$.agent'), '') FROM events WHERE kind = 'task_turn_pop' AND "+
		"json_extract(payload, '$."+PopForWait+"') IS NULL AND "+eventRequest+" IN ("+sqltext.Marks(len(rids))+") ORDER BY id"), rids...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[int64]bool{}
	for rows.Next() {
		var rid int64
		var turn string
		if err := rows.Scan(&rid, &turn); err != nil {
			return nil, err
		}
		if !seen[rid] {
			seen[rid] = true
			out[rid] = actor.IsPerson(turn)
		}
	}
	return out, rows.Err()
}

// EachPair calls f with the two integers of each row query reads.
func EachPair(q Q, query sqltext.SQL, args []any, f func(a, b int64)) error {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b int64
		if err := rows.Scan(&a, &b); err != nil {
			return err
		}
		f(a, b)
	}
	return rows.Err()
}

// EffectiveHead is HeadOfQueue past every head whose task is blocked on record, so the one-at-a-time rule falls on whatever the agent
// can actually act on. nil when nothing can be acted on.
func EffectiveHead(q Q, agent string) (*Request, error) {
	return firstUnblocked(q, agent, func(r *Request) bool { return r.Kind.String != "say" })
}

// EffectiveTaskHead is TaskHead past every task delivery whose task is blocked on record.
func EffectiveTaskHead(q Q, agent string) (*Request, error) {
	return firstUnblocked(q, agent, func(r *Request) bool { return r.Kind.String == "task" })
}

// firstUnblocked is the first queued request keep takes whose task is not blocked.
func firstUnblocked(q Q, agent string, keep func(*Request) bool) (*Request, error) {
	rows, err := QueuedFor(q, agent)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if !keep(r) {
			continue
		}
		if blocked, err := HeadTaskBlocked(q, agent, r); err != nil || !blocked {
			return r, err
		}
	}
	return nil, nil
}
