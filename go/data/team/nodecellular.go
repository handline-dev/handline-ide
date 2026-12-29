package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// NodeCellularLimit is whether the limit on cellular data holds on node (nodes.cellular_limit); it does on a machine with no row.
func NodeCellularLimit(q db.Q, node string) (bool, error) {
	on := true
	err := q.QueryRow("SELECT cellular_limit FROM nodes WHERE id = ?", node).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return on, err
}
