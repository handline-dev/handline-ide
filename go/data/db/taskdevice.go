package db

// SetTaskDevice keeps node as the machine task's session starts on, once: a task that has one keeps it.
func SetTaskDevice(q Q, task int64, node string) error {
	_, err := q.Exec("UPDATE tasks SET device = ? WHERE id = ? AND device IS NULL", node, task)
	return err
}
