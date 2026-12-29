package db

import (
	"context"
	"database/sql"
	"errors"
)

// NodeShare is node's own share and the people it names (both NULL when it set none) and its person (NULL for the master's own row before
// it has one); all NULL for a machine with no row.
func NodeShare(q *sql.DB, node string) (share, with sql.NullString, person sql.NullInt64, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT share, share_with, person FROM nodes WHERE id = ?", node).Scan(&share, &with, &person)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return share, with, person, err
}

// SetNodeShareOff puts node's share back to off.
func SetNodeShareOff(q Q, node, off string) error {
	_, err := q.Exec("UPDATE nodes SET share = ? WHERE id = ?", off, node)
	return err
}
