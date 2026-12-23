package reads

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/taskboard/watch"
)

// DataFolder is a workspace folder as data.status says it: the GitHub repo of its code, how many places hold the code, and how many
// of its branches are only on its machine.
type DataFolder struct {
	Folder           string  `json:"folder"`
	Copies           int     `json:"copies"`
	Repo             *string `json:"repo"`
	BranchesOnlyHere int     `json:"branches_only_here"`
}

// DataWorkspace is a workspace as data.status says it: the machine its folders are on and each folder.
type DataWorkspace struct {
	Workspace string       `json:"workspace"`
	Node      string       `json:"node"`
	Folders   []DataFolder `json:"folders"`
}

// DataRepo is the GitHub repo (owner/name) a folder's origin url names, nil for no origin or a host other than GitHub.
func DataRepo(origin string) *string {
	if r := watch.OriginRepo(origin); watch.RepoName(r) {
		return &r
	}
	return nil
}

// DataWorkspaces is data.status's workspaces: from what each machine last reported of its folders' origins and unpushed branches, kept
// on the board, so it runs no git. A folder with no GitHub repo is held by its machine only and reports no branches: the whole of it is
// only there.
func (e *Env) DataWorkspaces() ([]DataWorkspace, error) {
	rows, err := e.workspaceRows()
	if err != nil {
		return nil, err
	}
	out := []DataWorkspace{}
	for _, w := range rows {
		folders, err := team.FoldersOf(w.folder, w.added)
		if err != nil {
			return nil, fmt.Errorf("workspace %d: %w", w.id, err)
		}
		origins, err := team.OriginsOf(e.DB, w.id)
		if err != nil {
			return nil, err
		}
		unpushed, err := team.UnpushedOf(e.DB, w.id)
		if err != nil {
			return nil, err
		}
		each := []DataFolder{}
		for _, f := range folders {
			d := DataFolder{Folder: filepath.Base(f), Copies: 1, Repo: DataRepo(origins[f])}
			if d.Repo != nil {
				d.Copies, d.BranchesOnlyHere = 2, unpushed[f]
			}
			each = append(each, d)
		}
		out = append(out, DataWorkspace{Workspace: actor.Key(actor.Workspace, w.id), Node: w.machine, Folders: each})
	}
	return out, nil
}

type dataRow struct {
	id            int64
	folder, added string
	machine       string
}

func (e *Env) workspaceRows() ([]dataRow, error) {
	rs, err := e.DB.QueryContext(context.Background(), `SELECT id, folder, added_folders, COALESCE(NULLIF(machine, ''), ?) FROM workspaces ORDER BY id`,
		joined.NodeIDOf(e.Home))
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var rows []dataRow
	for rs.Next() {
		var w dataRow
		if err := rs.Scan(&w.id, &w.folder, &w.added, &w.machine); err != nil {
			return nil, err
		}
		rows = append(rows, w)
	}
	return rows, rs.Err()
}
