package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/actor"
)

// UnstartedWorkspace is the folder of workspace id when a first start that failed left it behind: nothing in it but its lead, no task
// its lead or it holds or opened, and its last operation of kind on name (the workspace's create) failed. "" when it is not.
func UnstartedWorkspace(q Q, id int64, name, kind string) (string, error) {
	var folder string
	var lead sql.NullInt64
	if err := q.QueryRow("SELECT folder, lead FROM workspaces WHERE id = ?", id).Scan(&folder, &lead); err != nil {
		return "", err
	}
	if !lead.Valid {
		return "", nil
	}
	var others, tasks int
	if err := q.QueryRow("SELECT COUNT(*) FROM agents WHERE workspace = ? AND id != ?", id, lead.Int64).Scan(&others); err != nil {
		return "", err
	}
	who := []any{actor.Key(actor.Agent, lead.Int64), actor.Key(actor.Workspace, id)}
	if err := q.QueryRow("SELECT COUNT(*) FROM tasks WHERE owner IN (?, ?) OR opened_by IN (?, ?)", append(who, who...)...).Scan(&tasks); err != nil {
		return "", err
	}
	var last string // a lead that started, or is starting, is not started twice
	err := q.QueryRow("SELECT state FROM operations WHERE kind = ? AND agent = ? AND state != 'running' ORDER BY updated_at DESC, rowid DESC LIMIT 1",
		kind, name).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if others > 0 || tasks > 0 || last != "failed" {
		return "", nil
	}
	return folder, nil
}
