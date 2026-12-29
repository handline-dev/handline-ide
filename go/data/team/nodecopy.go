package team

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
)

// NodeDevice is the device node signed in with, or an empty string when it has none.
func NodeDevice(q db.Q, node string) (string, error) {
	var device sql.NullString
	err := q.QueryRow("SELECT device FROM nodes WHERE id = ?", node).Scan(&device)
	return device.String, err
}
