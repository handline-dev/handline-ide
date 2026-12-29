package compose

import (
	"os"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// bringCommit is the worktree pool's Bring: the commit sha a moved task starts at, put into repo on the machine d is. On the main
// computer, a commit the repository lacks is read from its own work-mirror.git (a main that took over from its copy holds the claim
// commits only there); the pool refuses the start when it is still missing. On a runner the runner brings it (runner.work.fetch): from its
// own mirror, else over a direct link to the main computer. reg is nil without runners.
func bringCommit(home string, reg *nodes.Registry) func(d worktreepool.Disk, repo, ref, sha string) (string, error) {
	return func(d worktreepool.Disk, repo, ref, sha string) (string, error) {
		if node := d.Node(); node != "" {
			if reg == nil {
				return "", nil
			}
			return reg.WorkFetch(node, repo, ref, sha), nil
		}
		mirror := workbundle.MirrorRepo(home)
		if _, err := os.Stat(mirror); err != nil {
			return "", nil
		}
		d.Git(repo, 2*time.Minute, "fetch", "--quiet", "--no-tags", "--no-write-fetch-head", mirror, sha) // not there either: the pool says so
		return "", nil
	}
}
