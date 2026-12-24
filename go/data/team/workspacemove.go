package team

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// MovingWorkspace is a workspace as a move to another machine reads it: its machine ("" for none named) and its folders' columns.
type MovingWorkspace struct {
	ID                   int64
	Name, Machine        string
	Folder, AddedFolders string
}

// WorkspaceToMove is the workspace ws names (its key or its name); found false when there is none.
func WorkspaceToMove(q db.Q, ws string) (w MovingWorkspace, found bool, err error) {
	query, arg := sqltext.SQL("SELECT id, name, COALESCE(machine, ''), folder, added_folders FROM workspaces WHERE name = ?"), any(ws)
	if k, n, ok := actor.Parse(ws); ok && k == actor.Workspace {
		query, arg = "SELECT id, name, COALESCE(machine, ''), folder, added_folders FROM workspaces WHERE id = ?", n
	}
	err = q.QueryRow(string(query), arg).Scan(&w.ID, &w.Name, &w.Machine, &w.Folder, &w.AddedFolders)
	if errors.Is(err, sql.ErrNoRows) {
		return w, false, nil
	}
	return w, err == nil, err
}

// WorkspaceMachine is workspace id's machine; found false when the workspace is gone.
func WorkspaceMachine(q db.Q, id int64) (machine string, found bool, err error) {
	var m sql.NullString
	err = q.QueryRow("SELECT machine FROM workspaces WHERE id = ?", id).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return m.String, err == nil, err
}

// SetWorkspaceMachine sets workspace id's machine.
func SetWorkspaceMachine(q db.Q, id int64, machine string) error {
	res, err := q.Exec("UPDATE workspaces SET machine = ? WHERE id = ?", machine, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("workspace %d is gone", id)
	}
	return nil
}

// AgentsOfWorkspace are the keys of workspace id's agents, oldest first.
func AgentsOfWorkspace(q db.Q, id int64) ([]string, error) {
	return agentKeys(q, "SELECT id FROM agents WHERE workspace = ? ORDER BY id", id)
}

// SessionOpenOn is whether an agent of workspace id has a terminal open on node now.
func SessionOpenOn(q db.Q, id int64, node string) (bool, error) {
	var open bool
	err := q.QueryRow(`SELECT EXISTS (SELECT 1 FROM agent_state s JOIN agents a ON s.agent = 'a' || a.id
		WHERE a.workspace = ? AND s.node = ? AND COALESCE(s.terminal, '') != '')`, id, node).Scan(&open)
	return open, err
}

// NodeOn is whether node's switch is On; found false when no machine has that id.
func NodeOn(q db.Q, node string) (on, found bool, err error) {
	err = q.QueryRow("SELECT working FROM nodes WHERE id = ?", node).Scan(&on)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	return on, err == nil, err
}

// WorkspacesOn is how many workspaces name machine node; the master's own also holds those that name none, which this does not count.
func WorkspacesOn(q db.Q, node string) (int, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM workspaces WHERE machine = ?", node).Scan(&n)
	return n, err
}

// HeldWorkspace is a workspace and the machine its folders are on.
type HeldWorkspace struct {
	ID      int64
	Machine string
}

// HeldWorkspaces is each workspace and its machine, self for one with none named.
func HeldWorkspaces(q db.Q, self string) ([]HeldWorkspace, error) {
	return db.Collect[HeldWorkspace](q.Query("SELECT id, COALESCE(NULLIF(machine, ''), ?) FROM workspaces ORDER BY id", self))(func(rs *sql.Rows) (w HeldWorkspace, err error) {
		return w, rs.Scan(&w.ID, &w.Machine)
	})
}
