package team

import "github.com/handline/handline/go/data/db"

// MoveTask changes the device only if the caller's view of its current claim is still current.
// It must be called in the transaction that transfers the task and removes the old session.
func MoveTask(q db.Q, task int64, from, to string, claim int64) (bool, error) {
	result, err := q.Exec("UPDATE tasks SET device = ?, claim = claim + 1 WHERE id = ? AND device = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL", to, task, from, claim)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}
