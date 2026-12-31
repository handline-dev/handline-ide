package team

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// MovingWorkspace is a workspace as a move to another machine reads it: its machine and its folders' columns.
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

// NodeKnown is whether a machine has the id node.
func NodeKnown(q db.Q, node string) (bool, error) {
	var found bool
	err := q.QueryRow("SELECT EXISTS (SELECT 1 FROM nodes WHERE id = ?)", node).Scan(&found)
	return found, err
}

// WorkspacesOn is how many workspaces are on machine node.
func WorkspacesOn(q db.Q, node string) (int, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM workspaces WHERE machine = ?", node).Scan(&n)
	return n, err
}

// HeldWorkspace is a workspace, the machine its folders are on and its folders' columns.
type HeldWorkspace struct {
	ID                            int64
	Machine, Folder, AddedFolders string
}

// HeldWorkspaces is each workspace, its machine and its folders' columns.
func HeldWorkspaces(q db.Q) ([]HeldWorkspace, error) {
	return db.Collect[HeldWorkspace](q.Query("SELECT id, COALESCE(machine, ''), folder, added_folders FROM workspaces ORDER BY id"))(func(rs *sql.Rows) (w HeldWorkspace, err error) {
		return w, rs.Scan(&w.ID, &w.Machine, &w.Folder, &w.AddedFolders)
	})
}

// FolderRow is a workspace's id and its folders' columns.
type FolderRow struct {
	ID                   int64
	Folder, AddedFolders string
}

// FolderColumns are every workspace's folders' columns, whatever machine it is on.
func FolderColumns(q db.Q) ([]FolderRow, error) {
	return db.Collect[FolderRow](q.Query("SELECT id, folder, added_folders FROM workspaces ORDER BY id"))(func(rs *sql.Rows) (w FolderRow, err error) {
		return w, rs.Scan(&w.ID, &w.Folder, &w.AddedFolders)
	})
}

// NodeIDs are the node ids of the machines of the cluster.
func NodeIDs(q db.Q) ([]string, error) {
	return db.Collect[string](q.Query("SELECT id FROM nodes ORDER BY id"))(func(rs *sql.Rows) (id string, err error) {
		return id, rs.Scan(&id)
	})
}

// AgentStatus is the status text a stored agent view serves, with the reason it carries.
type AgentStatus struct{ Reason, Text string }

// AgentStatuses is the served status of each agent that has a stored view, by agent key.
func AgentStatuses(q db.Q) (map[string]AgentStatus, error) {
	out := map[string]AgentStatus{}
	rows, err := q.Query("SELECT agent, view FROM agent_view")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var agent, view string
		var v struct {
			Status AgentStatus `json:"status"`
		}
		if rows.Scan(&agent, &view) == nil && json.Unmarshal([]byte(view), &v) == nil {
			out[agent] = v.Status
		}
	}
	return out, rows.Err()
}

// ForgetMachine gives the workspaces kept on node, a machine that is gone, to the main computer (main) and drops node's workspace
// copies. The count of branches only on node goes with it; the origins stay, as a folder is cloned again from them.
func ForgetMachine(q db.Q, node, main string) error {
	if _, err := q.Exec("UPDATE workspaces SET machine = ?, unpushed = '{}' WHERE machine = ?", main, node); err != nil {
		return err
	}
	if _, err := q.Exec("UPDATE agents SET device_pick = NULL WHERE device_pick = ?", node); err != nil {
		return err
	}
	_, err := q.Exec("DELETE FROM workspace_copies WHERE node = ?", node)
	return err
}
