package db

import (
	"database/sql"
	"errors"
)

// OpenClaimOf is the live task agent holds and its claim; task 0 for an agent that holds none.
func OpenClaimOf(q Q, agent string) (task, claim int64, err error) {
	err = q.QueryRow(`SELECT t.id, t.claim FROM agent_state a JOIN tasks t ON t.id = a.current_task
		WHERE a.agent = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL`, agent).Scan(&task, &claim)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return task, claim, err
}

// ClaimHolds says whether task is still at claim and not kept on another machine than node: a move changes both at once. Task 0 holds.
func ClaimHolds(q Q, task, claim int64, node string) (bool, error) {
	if task == 0 {
		return true, nil
	}
	var held int
	err := q.QueryRow("SELECT 1 FROM tasks WHERE id = ? AND claim = ? AND (device IS NULL OR device = ?)", task, claim, node).Scan(&held)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// TaskDevice is the machine task is kept on, "" for none.
func TaskDevice(q Q, task int64) string {
	var device sql.NullString
	if q.QueryRow("SELECT device FROM tasks WHERE id = ?", task).Scan(&device) != nil {
		return ""
	}
	return device.String
}
