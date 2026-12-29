package db

// SetTaskDevice keeps node as the machine task's session starts on, once: a task that has one keeps it.
func SetTaskDevice(q Q, task int64, node string) error {
	_, err := q.Exec("UPDATE tasks SET device = ? WHERE id = ? AND device IS NULL", node, task)
	return err
}

// MoveTask changes the device only if the caller's view of its current claim is still current.
// Call it in the transaction that transfers the task and removes the old session.
func MoveTask(q Q, task int64, from, to string, claim int64, runAs string) (bool, error) {
	result, err := q.Exec("UPDATE tasks SET device = ?, claim = claim + 1, run_as = NULLIF(?, '') WHERE id = ? AND device = ? AND claim = ? AND done_evidence IS NULL AND discarded_by IS NULL", to, runAs, task, from, claim)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// ForgetNode removes a gone machine from the agents that last ran on it. Tasks stay assigned until a person moves them.
func ForgetNode(q Q, node string) error {
	_, err := q.Exec("UPDATE agent_state SET node = NULL WHERE node = ?", node)
	return err
}

// ClearTaskDevice lets go of the machine task kept, from, so its next session is placed again; the claim moves on, so the old machine's
// session can write nothing for it.
func ClearTaskDevice(q Q, task int64, from string) error {
	_, err := q.Exec("UPDATE tasks SET device = NULL, claim = claim + 1 WHERE id = ? AND device = ?", task, from)
	return err
}
