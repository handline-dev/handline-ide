package db

import (
	"context"
	"database/sql"
	"errors"
)

// NodeLend is node's own lend (NULL when it set none) and its person (NULL for the master's own row before it has one); both NULL
// for a machine with no row.
func NodeLend(q *sql.DB, node string) (lend sql.NullString, person sql.NullInt64, err error) {
	err = q.QueryRowContext(context.Background(), "SELECT lend, person FROM nodes WHERE id = ?", node).Scan(&lend, &person)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return lend, person, err
}
