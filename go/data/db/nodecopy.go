package db

// SetNodeKeepCopy sets whether node keeps a copy of the board; found is false when node has no row.
func SetNodeKeepCopy(q Q, node string, on bool) (found bool, err error) {
	res, err := q.Exec("UPDATE nodes SET keep_copy = ? WHERE id = ?", on, node)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}
