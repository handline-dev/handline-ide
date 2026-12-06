package proposalwrites

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/internal/worktreeprune"
)

// clear removes the worktrees leaving planned, in order, and says what went. refused is why one did not go: the agent is then not
// deleted, and those removed before it stay removed (each was merged and clean, or went by the founder's answer).
func (e *Env) clear(agent string, plans []worktreeprune.Leave) (said, refused string) {
	var done []string
	for _, l := range plans {
		path := l.Wt.Path
		switch l.How {
		case worktreeprune.Save:
			branch, err := worktreeprune.Rescue(path, agent, time.Now())
			if err != nil {
				return "", e.notCleared(agent, path, err.Error(), done)
			}
			done = append(done, path+" is removed; what it held is on "+branch)
		case worktreeprune.Force:
			if ok, why := worktreeprune.RemoveForce(path); !ok {
				return "", e.notCleared(agent, path, why, done)
			}
			done = append(done, path+" is removed with what it held")
		default:
			if ok, why := worktreeprune.Remove(path); !ok {
				return "", e.notCleared(agent, path, why, done)
			}
			if worktreeprune.DeleteMergedBranch(l.Repo, l.Wt.Branch) {
				done = append(done, path+" is removed with its branch "+l.Wt.Branch)
			} else {
				done = append(done, path+" is removed")
			}
		}
	}
	if len(done) == 0 {
		return "", ""
	}
	return " Its worktrees: " + strings.Join(done, "; ") + ".", ""
}

func (e *Env) notCleared(agent, path, why string, done []string) string {
	s := fmt.Sprintf("%s could not be removed (%s), so %s is not deleted.", path, why, addr.Ref(agent))
	if len(done) > 0 {
		s += " Removed before it: " + strings.Join(done, "; ") + "."
	}
	return s
}
