package daemon

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// workCommitted is work.committed, from the post-commit hook of an agent's worktree on this machine: the worktree's HEAD is kept under
// the local ref of the agent's task's claim, in the repository of the workspace folder the worktree belongs to. Nothing is pushed: the
// ref only keeps the commits where git's own cleaning will not take them, and a move or a mirror reads them from it.
func (d *Daemon) workCommitted(c *rpc.Conn, p map[string]any) (any, error) {
	if c.Caller.Kind != "agent" {
		return nil, rpc.Refused("work.committed is an agent's own hook", "agent", "")
	}
	folder, _ := p["folder"].(string)
	repo, err := d.workspaceFolderOf(folder)
	if err != nil {
		return nil, err
	}
	if repo == "" {
		return nil, rpc.Refused(folder+" is not a worktree of a workspace's folder", "folder", "")
	}
	if err := workcopy.KeepLocal(d.db, c.Caller.Key, d.nodes.Self, repo, folder, time.Now()); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}

// workspaceFolderOf is the workspace folder whose repository the worktree at folder belongs to, "" when none.
func (d *Daemon) workspaceFolderOf(folder string) (string, error) {
	open, err := team.OpenFolders(d.db)
	if err != nil {
		return "", err
	}
	common := gitrun.Run(folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if common.RC != 0 {
		return "", nil
	}
	want, err := filepath.EvalSymlinks(filepath.Dir(strings.TrimSpace(common.Stdout)))
	if err != nil {
		return "", nil
	}
	for _, f := range open {
		if got, err := filepath.EvalSymlinks(f); err == nil && got == want {
			return f, nil
		}
	}
	return "", nil
}
