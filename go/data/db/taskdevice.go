package db

// SetTaskDevice keeps node as the machine task's session starts on, once: a task that has one keeps it.
func SetTaskDevice(q Q, task int64, node string) error {
	_, err := q.Exec("UPDATE tasks SET device = ? WHERE id = ? AND device IS NULL", node, task)
	return err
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
