package worktreeprune

import (
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

// Landings is what the task board knows of branches that landed under other commits: the lander folds a branch's commits into new
// ones, so git cherry cannot see that it landed. A branch whose HEAD is the tip a closed task recorded counts as landed when that task
// was discarded, or was done and every commit recorded for it is on the default branch (gitrun.Find).
type Landings struct {
	tips map[string][]team.ClosedTip
}

// LoadLandings reads the tips closed tasks recorded.
func LoadLandings(q db.Q) (*Landings, error) {
	tips, err := team.ClosedTaskTips(q)
	if err != nil {
		return nil, err
	}
	return &Landings{tips: tips}, nil
}

// Has is whether the work at tip landed on base, as a task recorded it; false for a nil Landings.
func (l *Landings) Has(base gitrun.Base, path, tip string) bool {
	if l == nil || tip == "" {
		return false
	}
	for _, c := range l.tips[tip] {
		if !c.Done || onBase(base, path, c.Commits) {
			return true
		}
	}
	return false
}

// onBase is whether every one of commits is on base's default branch; false for none.
func onBase(base gitrun.Base, path string, commits []gitrun.AuthoredCommit) bool {
	if len(commits) == 0 || base.FullRef() == "" {
		return false
	}
	found, err := gitrun.Find(path, commits, base.FullRef())
	if err != nil {
		return false
	}
	on := make([]bool, len(commits))
	for _, f := range found {
		for _, r := range f.Of {
			on[r] = true
		}
	}
	for _, ok := range on {
		if !ok {
			return false
		}
	}
	return true
}

func headOf(path string) string {
	r := gitrun.Run(path, "rev-parse", "HEAD")
	if r.RC != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}
