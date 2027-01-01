package db

import (
	"database/sql"

	"github.com/handline/handline/go/kit/actor"
)

// A task's request (tasks.request) is the founder request it serves: the number of that request's own task, NULL for an agent's own work.
// It is set from the founder's words only: when the task is made, when a task of the request is made to wait on it, and when an agent opens
// work that serves his comment (task.new request, task.edit request). tasks.from_request records the person's message that made it.

// TaskRequest is task tid's request, null when it serves none; sql.ErrNoRows when there is no such task.
func TaskRequest(q Q, tid int64) (sql.NullInt64, error) {
	var req sql.NullInt64
	err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req)
	return req, err
}

// SetTaskRequest gives a person's own task its request, or inherits its parent's request.
func SetTaskRequest(q Q, tid int64) error {
	var parent sql.NullInt64
	var openedBy string
	var reporter sql.NullString
	if err := q.QueryRow("SELECT parent_task, opened_by, reporter FROM tasks WHERE id = ?", tid).Scan(&parent, &openedBy, &reporter); err != nil {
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
	}
	if !req.Valid {
		return nil
	}
	_, err := q.Exec("UPDATE tasks SET request = ?, own_part = CASE WHEN ? = id THEN 'open' ELSE NULL END WHERE id = ?", req, req, tid)
	return err
}

// ownedByCheckAgent reports whether owner has the check role.
func ownedByCheckAgent(q Q, owner string) (bool, error) {
	var check bool
	err := q.QueryRow("SELECT EXISTS (SELECT 1 FROM agents WHERE 'a' || id = ? AND role = 'check')", owner).Scan(&check)
	return check, err
}

// inheritRequest: task tid, which serves a request, made to wait on blocksOn, a later task of none (an audit, a landing), brings it in.
func inheritRequest(q Q, tid, blocksOn int64) error {
	_, err := q.Exec("UPDATE tasks SET request = (SELECT w.request FROM tasks w WHERE w.id = ?) WHERE id = ? AND request IS NULL "+
		"AND id > ? AND EXISTS (SELECT 1 FROM tasks w WHERE w.id = ? AND w.request IS NOT NULL)", tid, blocksOn, tid, tid)
	return err
}
