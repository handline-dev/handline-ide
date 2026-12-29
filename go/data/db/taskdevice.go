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

// ForgetNode takes node off the tasks that start on it and off the agents that last ran on it, for a machine that is gone: they place
// again on another.
func ForgetNode(q Q, node string) error {
	if _, err := q.Exec("UPDATE tasks SET device = NULL WHERE device = ?", node); err != nil {
		return err
	}
	_, err := q.Exec("UPDATE agent_state SET node = NULL WHERE node = ?", node)
	return err
}

// MoveTaskDevice replaces from, the machine task kept and its person then set to Off, with node.
func MoveTaskDevice(q Q, task int64, from, node string) error {
	_, err := q.Exec("UPDATE tasks SET device = ? WHERE id = ? AND device = ?", node, task, from)
	return err
}

// ClearTaskDevice lets go of the machine task kept, from, so its next session is placed again; the claim moves on, so the old machine's
// session can write nothing for it.
func ClearTaskDevice(q Q, task int64, from string) error {
	_, err := q.Exec("UPDATE tasks SET device = NULL, claim = claim + 1 WHERE id = ? AND device = ?", task, from)
	return err
}
