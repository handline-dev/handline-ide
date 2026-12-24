package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// NodeKeepsCopy is whether node's owner has it keep a copy of the board (nodes.keep_copy); a machine with no row keeps one.
func NodeKeepsCopy(q db.Q, node string) (bool, error) {
	var on bool
	err := q.QueryRow("SELECT keep_copy FROM nodes WHERE id = ?", node).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return on, err
}

// NodesKeepingCopy is the machines other than self that keep a copy of the board, in the order they joined.
func NodesKeepingCopy(q db.Q, self string) ([]string, error) {
	return db.Collect[string](q.Query("SELECT id FROM nodes WHERE keep_copy = 1 AND id != ? ORDER BY joined_at, id", self))(scanNodeID)
}

// scanNodeID reads a row of one machine id.
func scanNodeID(rs *sql.Rows) (id string, err error) { return id, rs.Scan(&id) }

// NodeDevice is the device node signed in with, or an empty string when it has none.
func NodeDevice(q db.Q, node string) (string, error) {
	var device sql.NullString
	err := q.QueryRow("SELECT device FROM nodes WHERE id = ?", node).Scan(&device)
	return device.String, err
}
