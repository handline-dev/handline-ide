package db

import (
	"context"
	"database/sql"
	"errors"
)

// NodeShare is node's own share (NULL when it set none) and its person (NULL for the master's own row before it has one); both NULL for a
// machine with no row.
func NodeShare(q *sql.DB, node string) (share sql.NullString, person sql.NullInt64, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT share, person FROM nodes WHERE id = ?", node).Scan(&share, &person)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return share, person, err
}

// SetNodeShareOff puts node's share back to off.
func SetNodeShareOff(q Q, node, off string) error {
	_, err := q.Exec("UPDATE nodes SET share = ? WHERE id = ?", off, node)
	return err
}

// NodeOwnTasks is node's own_tasks setting, NULL when its person set none or the machine has no row.
func NodeOwnTasks(q Q, node string) (choice sql.NullString, err error) {
	err = q.QueryRow("SELECT own_tasks FROM nodes WHERE id = ?", node).Scan(&choice)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return choice, err
}
