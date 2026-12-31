// Package lifecycle is the daemon's session lifecycle: the idle-close settings, and starting, parking, waking and recovering
// sessions. What it does not own it reaches through the small interfaces in deps.go; tests use fakes.
package lifecycle

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

func expandUser(p string) string {
	if p == "~" {
		return paths.UserHome()
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(paths.UserHome(), p[2:])
	}
	return p
}

// ExpandRepo is a workspace folder as a path git can run in: ~ taken to the home, links resolved; "" stays "".
func ExpandRepo(p string) string {
	if p == "" {
		return ""
	}
	return realpath(expandUser(p))
}

// GoneFolder is placement.Placer.FolderGone: the folder agent works in when this machine says there is nothing at its path. One that
// cannot be looked at (a permission, a disk not answering) is not called gone, and an agent whose own folder is a repository by itself
// (not a worktree of the one that is gone) goes on in it.
func GoneFolder(roster *team.Roster) func(agent string) string {
	return func(agent string) string {
		repo := roster.RepoOf(agent)
		if repo == "" {
			return ""
		}
		if _, err := os.Stat(expandUser(repo)); !errors.Is(err, fs.ErrNotExist) {
			return ""
		}
		if row, err := db.GetAgentState(roster.DB, agent); err == nil && row != nil {
			own := worktreepaths.WorktreePath(row.Worktree.String)
			if fi, err := os.Stat(filepath.Join(own, ".git")); own != "" && err == nil && fi.IsDir() {
				return ""
			}
		}
		return repo
	}
}

// realpath resolves symlinks as far as the path exists, like os.path.realpath.
func realpath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	rest := ""
	for cur := abs; ; cur = filepath.Dir(cur) {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(r, rest)
		}
		if cur == filepath.Dir(cur) {
			return abs
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}
