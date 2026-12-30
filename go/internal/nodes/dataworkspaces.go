package nodes

import (
	"fmt"
	"path/filepath"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/taskboard/watch"
)

// dataFolder is a workspace folder as data.status says it: the GitHub repo of its code, how many places hold the code, and how many
// of its branches are only on its machine.
type dataFolder struct {
	Folder           string  `json:"folder"`
	Copies           int     `json:"copies"`
	Repo             *string `json:"repo"`
	BranchesOnlyHere int     `json:"branches_only_here"`
}

// dataWorkspace is a workspace as data.status says it: the machine its folders are on and each folder.
type dataWorkspace struct {
	Workspace string       `json:"workspace"`
	Node      string       `json:"node"`
	Folders   []dataFolder `json:"folders"`
}

// dataRepo is the GitHub repo (owner/name) a folder's origin url names, nil for no origin or a host other than GitHub.
func dataRepo(origin string) *string {
	if r := watch.OriginRepo(origin); watch.RepoName(r) {
		return &r
	}
	return nil
}

// dataWorkspaces is data.status's workspaces: from what each machine last reported of its folders' origins and unpushed branches, kept
// on the board, so it runs no git. A folder with no GitHub repo is held by its machine only and reports no branches: the whole of it is
// only there.
func (r *Registry) dataWorkspaces() ([]dataWorkspace, error) {
	rows, err := team.HeldWorkspaces(r.DB)
	if err != nil {
		return nil, err
	}
	out := []dataWorkspace{}
	for _, w := range rows {
		folders, err := team.FoldersOf(w.Folder, w.AddedFolders)
		if err != nil {
			return nil, fmt.Errorf("workspace %d: %w", w.ID, err)
		}
		origins, err := team.OriginsOf(r.DB, w.ID)
		if err != nil {
			return nil, err
		}
		unpushed, err := team.UnpushedOf(r.DB, w.ID)
		if err != nil {
			return nil, err
		}
		each := []dataFolder{}
		for _, f := range folders {
			d := dataFolder{Folder: filepath.Base(f), Copies: 1, Repo: dataRepo(origins[f])}
			if d.Repo != nil {
				d.Copies, d.BranchesOnlyHere = 2, unpushed[f]
			}
			each = append(each, d)
		}
		out = append(out, dataWorkspace{Workspace: actor.Key(actor.Workspace, w.ID), Node: w.Machine, Folders: each})
	}
	return out, nil
}
