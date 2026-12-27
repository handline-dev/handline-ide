package compose

import (
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// deskSweep is the worktree pass: each workspace folder's worktrees, those of other tools and by hand too, join the pool as they are
// (worktreepool.Adopt), a repo looked at again each deskAdoptEvery, and at once when it failed.
type deskSweep struct {
	lc      *Lifecycle
	home    string
	log     func(string, ...any)
	adopted map[string]time.Time
}

// deskAdoptEvery is how often a repo's worktrees are looked at again for ones nobody made through the pool.
const deskAdoptEvery = 10 * time.Minute

func (d *deskSweep) Run() error {
	if d.lc.Desks == nil {
		return nil
	}
	if d.adopted == nil {
		d.adopted = map[string]time.Time{}
	}
	roster := team.NewRoster(d.home)
	for _, agent := range paths.ListAgents(d.home) {
		repo := lifecycle.ExpandRepo(roster.RepoOf(agent))
		if repo == "" || time.Since(d.adopted[repo]) < deskAdoptEvery {
			continue
		}
		if remote, why := d.remote(agent); why != "" || !remote && team.CheckoutProblem(repo) != "" {
			continue // on another machine, a repo that is no checkout fails the adopt, which is tried again
		}
		n, err := d.lc.Desks.Adopt(agent, repo)
		if err != nil {
			d.log("  desks: %s: %v", repo, err)
			continue
		}
		d.adopted[repo] = time.Now()
		if n > 0 {
			d.log("  desks: %d folder(s) of %s joined the pool as they are", n, repo)
		}
	}
	return nil
}

// remote is whether agent's project is on another machine, or why that machine cannot be reached now.
func (d *deskSweep) remote(agent string) (bool, string) {
	if d.lc.Desks.Disk == nil {
		return false, ""
	}
	disk, why := d.lc.Desks.Disk(agent)
	return disk != nil, why
}
