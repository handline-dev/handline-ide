package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
)

// WorkspaceOfAgent is the workspace agent (its key) belongs to, 0 for none.
func WorkspaceOfAgent(q db.Q, agent string) (int64, error) {
	var ws sql.NullInt64
	err := q.QueryRow("SELECT workspace FROM agents WHERE 'a' || id = ?", agent).Scan(&ws)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return ws.Int64, err
}
