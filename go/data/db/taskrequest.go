package db

import (
	"database/sql"

	"github.com/handline/handline/go/kit/actor"
)

// A task's request (tasks.request) is the founder request it serves: the number of that request's own task, NULL for an agent's own work.
// It is set from the founder's words only: when the task is made, when a task of the request is made to wait on it, and when an agent opens
// work that serves his comment (task.new request, task.edit request). tasks.turn_origin is the founder's message a task became a request from
// in that turn (turnRequest).

// TaskRequest is task tid's request, null when it serves none; sql.ErrNoRows when there is no such task.
func TaskRequest(q Q, tid int64) (sql.NullInt64, error) {
	var req sql.NullInt64
	err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req)
	return req, err
}

// SetTaskRequest gives the new task tid its request, by the first rule that holds: a task with no parent that answers to the founder (its
// reporter, else its opener) is a request of its own; a task with a parent serves its parent's; a task an agent opens, unless a check agent owns it, serves the request
// its turn's founder message makes, the first one opened after it (turnRequest). The task the agent holds gives none: an agent's own work done while holding a
// request is not that request's.
func SetTaskRequest(q Q, tid int64) error {
	var parent sql.NullInt64
	var openedBy, owner string
	var reporter sql.NullString
	if err := q.QueryRow("SELECT parent_task, opened_by, owner, reporter FROM tasks WHERE id = ?", tid).Scan(&parent, &openedBy, &owner, &reporter); err != nil {
		return err
	}
	var req sql.NullInt64
	switch {
	case !parent.Valid && (actor.IsPerson(reporter.String) || (!reporter.Valid && actor.IsPerson(openedBy))):
		req = sql.NullInt64{Int64: tid, Valid: true}
	case parent.Valid:
		if err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", parent.Int64).Scan(&req); err != nil {
			return err
		}
	case !actor.IsPerson(openedBy) && !actor.IsPerson(owner) && owner != Gate:
		check, err := ownedByCheckAgent(q, owner)
		if err != nil || check {
			return err
		}
		if req, err = turnRequest(q, tid, openedBy); err != nil {
			return err
		}
	}
	if !req.Valid {
		return nil
	}
	_, err := q.Exec("UPDATE tasks SET request = ? WHERE id = ?", req, tid)
	return err
}

// ownedByCheckAgent: agent owner has the check role, so its tasks (audits, reviews, landings) gate other work and serve no message.
func ownedByCheckAgent(q Q, owner string) (bool, error) {
	var check bool
	err := q.QueryRow("SELECT EXISTS (SELECT 1 FROM agents WHERE name = ? AND role = 'check')", owner).Scan(&check)
	return check, err
}

// turnStart is when agent's turn began: its last Stop, 0 for none.
const turnStart = "COALESCE((SELECT MAX(ts) FROM events WHERE agent = ?1 AND kind IN ('Stop', 'StopFailure')), 0)"

// turnRequest is the request of task tid, opened by agent in a turn that brought the founder's message (typed to it since its last Stop),
// by the newest of them, for the first task agent opens after it landed only: a sub-task, a gate, a task for a person or a task for a check agent (an audit, a review, a landing) does not count,
// and a task opened in the second it landed is before it (an agent takes longer than that to act on it). The message is the request of the task that holds its
// thread (its top message made a task, or gave a task its turn_origin); else, when the message is a thread's top, tid's own, with the
// message as its turn_origin; else none. A comment of the founder's gives none: work that serves it says so (a parent, a wait, a request).
func turnRequest(q Q, tid int64, agent string) (sql.NullInt64, error) {
	var req sql.NullInt64
	var rid, top int64
	err := q.QueryRow("SELECT r.id FROM requests r WHERE r.target = ?1 AND r.landed_at >= "+turnStart+
		" AND r.requester GLOB 'p[0-9]*' AND r.kind = 'say' AND r.founder_auth >= 1 "+
		"AND NOT EXISTS (SELECT 1 FROM tasks o WHERE o.opened_by = ?1 AND o.id < ?2 AND o.created_at > r.landed_at AND o.parent_task IS NULL "+
		"AND o.owner NOT GLOB 'p[0-9]*' AND o.owner != ?3 AND NOT EXISTS (SELECT 1 FROM agents c WHERE c.name = o.owner AND c.role = 'check')) "+
		"ORDER BY r.landed_at DESC, r.id DESC LIMIT 1", agent, tid, Gate).Scan(&rid)
	if err == sql.ErrNoRows {
		return req, nil
	} else if err != nil {
		return req, err
	}
	// Each step up reads one request by its id: joining the view in the recursion reads every request of every store.
	if err := q.QueryRow("WITH RECURSIVE up(id) AS (SELECT ? UNION SELECT (SELECT parent_id FROM requests r WHERE r.id = up.id) FROM up WHERE up.id IS NOT NULL) "+
		"SELECT id FROM up WHERE id IS NOT NULL AND EXISTS (SELECT 1 FROM requests r WHERE r.id = up.id AND r.parent_id IS NULL)", rid).Scan(&top); err != nil {
		return req, err
	}
	err = q.QueryRow("SELECT request FROM tasks WHERE id = COALESCE((SELECT id FROM tasks WHERE from_request = ?1 ORDER BY id LIMIT 1), "+
		"(SELECT task_id FROM task_requests WHERE request_id = ?1 ORDER BY task_id LIMIT 1), (SELECT id FROM tasks WHERE turn_origin = ?1 ORDER BY id LIMIT 1))", top).Scan(&req)
	if err != sql.ErrNoRows {
		return req, err
	}
	if top != rid {
		return req, nil
	}
	return startRequest(q, tid, rid)
}

// startRequest makes task tid a request of its own, from the founder's words rid (its turn_origin).
func startRequest(q Q, tid, rid int64) (sql.NullInt64, error) {
	if _, err := q.Exec("UPDATE tasks SET turn_origin = ? WHERE id = ?", rid, tid); err != nil {
		return sql.NullInt64{}, err
	}
	return sql.NullInt64{Int64: tid, Valid: true}, nil
}

// inheritRequest: task tid, which serves a request, made to wait on blocksOn, a later task of none (an audit, a landing), brings it in.
func inheritRequest(q Q, tid, blocksOn int64) error {
	_, err := q.Exec("UPDATE tasks SET request = (SELECT w.request FROM tasks w WHERE w.id = ?) WHERE id = ? AND request IS NULL "+
		"AND id > ? AND EXISTS (SELECT 1 FROM tasks w WHERE w.id = ? AND w.request IS NOT NULL)", tid, blocksOn, tid, tid)
	return err
}
