package db

// SetWrittenAt gives a row entered from a board set aside (internal/setaside) the time it was written there: a task's created_at, a
// comment's, a request's ts.
func SetWrittenAt(q Q, table string, id int64, at float64) error {
	var err error
	switch table {
	case "tasks":
		_, err = q.Exec("UPDATE tasks SET created_at = ? WHERE id = ?", int64(at), id)
	case "task_comments":
		_, err = q.Exec("UPDATE task_comments SET created_at = ? WHERE id = ?", at, id)
	case "requests":
		_, err = q.Exec("UPDATE requests SET ts = ?, state_at = ? WHERE id = ?", int64(at), int64(at), id)
	}
	return err
}
