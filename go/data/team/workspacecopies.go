package team

import (
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// CopyPathsOn lists the local repository folders in workspace copies on node.
func CopyPathsOn(q db.Q, node string) ([]string, error) {
	rows, err := q.Query("SELECT folders FROM workspace_copies WHERE node = ?", node)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var folders map[string]string
		if err := json.Unmarshal([]byte(raw), &folders); err != nil {
			return nil, err
		}
		for _, path := range folders {
			if filepath.IsAbs(path) {
				seen[filepath.Clean(path)] = true
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(seen))
	for path := range seen {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}

// CopyFolders is where a workspace's copy on a machine keeps each of its folders, by the folder as the workspace's own machine names it.
// ok is false for a machine with no copy.
func CopyFolders(q db.Q, workspace int64, node string) (folders map[string]string, ok bool, err error) {
	var raw string
	err = q.QueryRow("SELECT folders FROM workspace_copies WHERE workspace = ? AND node = ?", workspace, node).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	folders = map[string]string{}
	if err := json.Unmarshal([]byte(raw), &folders); err != nil {
		return nil, false, err
	}
	return folders, true, nil
}

// KeepCopy records that node holds a copy of workspace, its folders cloned where folders says.
func KeepCopy(q db.Q, workspace int64, node string, folders map[string]string, now int64) error {
	raw, err := json.Marshal(folders)
	if err != nil {
		return err
	}
	_, err = q.Exec("INSERT INTO workspace_copies(workspace, node, folders, copied_at) VALUES(?,?,?,?) "+
		"ON CONFLICT(workspace, node) DO UPDATE SET folders = excluded.folders, copied_at = excluded.copied_at", workspace, node, string(raw), now)
	return err
}

// OriginalFolder maps a folder on node back to the workspace folder that its origin is keyed by.
func OriginalFolder(q db.Q, workspace int64, node, self, local string) (string, bool, error) {
	site, err := SiteOf(q, workspace)
	if err != nil {
		return "", false, err
	}
	if node == site.Machine || site.Machine == "" && node == self {
		for _, folder := range site.Folders {
			if folder == local {
				return folder, true, nil
			}
		}
		return "", false, nil
	}
	folders, found, err := CopyFolders(q, workspace, node)
	if err != nil || !found {
		return "", false, err
	}
	original := ""
	for from, to := range folders {
		if to == local {
			if original != "" {
				return "", false, nil
			}
			original = from
		}
	}
	return original, original != "", nil
}

// LocalFolder maps a workspace folder to its copy on node.
func LocalFolder(q db.Q, workspace int64, node, self, original string) (string, bool, error) {
	site, err := SiteOf(q, workspace)
	if err != nil {
		return "", false, err
	}
	if node == site.Machine || site.Machine == "" && node == self {
		for _, folder := range site.Folders {
			if folder == original {
				return folder, true, nil
			}
		}
		return "", false, nil
	}
	folders, found, err := CopyFolders(q, workspace, node)
	if err != nil || !found {
		return "", false, err
	}
	local := folders[original]
	return local, local != "", nil
}

// WorkspaceSite is where a workspace lives: its name, its machine ("" for the main computer) and its folders (the main one first).
type WorkspaceSite struct {
	Name, Machine string
	Folders       []string
}

// SiteOf is workspace id's WorkspaceSite.
func SiteOf(q db.Q, id int64) (WorkspaceSite, error) {
	var s WorkspaceSite
	var main, added string
	var machine sql.NullString
	if err := q.QueryRow("SELECT name, COALESCE(machine, ''), folder, added_folders FROM workspaces WHERE id = ?", id).Scan(&s.Name, &machine, &main, &added); err != nil {
		return s, err
	}
	s.Machine = machine.String
	var more []string
	_ = json.Unmarshal([]byte(added), &more)
	s.Folders = []string{filepath.Clean(main)}
	for _, f := range more {
		s.Folders = append(s.Folders, filepath.Clean(f))
	}
	return s, nil
}

// CopyWant is a workspace and a machine an open task of it is placed on.
type CopyWant struct {
	Workspace int64
	Node      string
}

// CopyWants are the workspaces open tasks are placed on a machine for, or a person picked a machine for one of their agents: each pair once.
func CopyWants(q db.Q) ([]CopyWant, error) {
	return db.Collect[CopyWant](q.Query("SELECT a.workspace, t.device FROM tasks t JOIN agents a ON 'a' || a.id = t.owner " +
		"WHERE t.device IS NOT NULL AND t.device != '' AND a.workspace IS NOT NULL AND t.done_evidence IS NULL AND t.discarded_by IS NULL " +
		"UNION SELECT workspace, device_pick FROM agents WHERE device_pick IS NOT NULL AND workspace IS NOT NULL " +
		"ORDER BY 1, 2"))(func(rows *sql.Rows) (w CopyWant, err error) { return w, rows.Scan(&w.Workspace, &w.Node) })
}

// CopyAgents names the agents with open tasks placed on this workspace and machine, or with the machine picked.
func CopyAgents(q db.Q, workspace int64, node string) ([]string, error) {
	return db.Collect[string](q.Query("SELECT t.owner FROM tasks t JOIN agents a ON 'a' || a.id = t.owner WHERE a.workspace = ? AND t.device = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL "+
		"UNION SELECT 'a' || id FROM agents WHERE workspace = ? AND device_pick = ?", workspace, node, workspace, node))(func(rows *sql.Rows) (agent string, err error) { return agent, rows.Scan(&agent) })
}

// CopyRepoOf is the folder agent's (its key) project is in on node, the machine it runs or starts on: repo as it is on the workspace's
// machine, else the folder of the workspace's copy there that stands for repo. wait is that the machine holds no copy yet.
func CopyRepoOf(q db.Q, agent, node, self, repo string) (folder string, wait bool, err error) {
	if node == "" {
		return repo, false, nil
	}
	var ws sql.NullInt64
	kind, id, ok := actor.Parse(agent)
	if !ok || kind != actor.Agent {
		return repo, false, nil
	}
	if err := q.QueryRow("SELECT workspace FROM agents WHERE id = ?", id).Scan(&ws); err != nil || !ws.Valid {
		return repo, false, nil
	}
	site, err := SiteOf(q, ws.Int64)
	if err != nil || node == site.Machine || site.Machine == "" && node == self {
		return repo, false, err
	}
	folders, held, err := CopyFolders(q, ws.Int64, node)
	if err != nil || !held {
		return repo, !held, err
	}
	if to := folders[filepath.Clean(repo)]; to != "" {
		return to, false, nil
	}
	return repo, true, nil // a folder added after the copy was made: it is copied next
}
