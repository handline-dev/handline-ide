package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

// landsOn is where a branch for agent's work is made: the default branch of the folder of its workspace that has branch already (its
// own first, then the others), else of its own folder; folder is the one named when it is not its own. gitrun's guess for the base
// when it has no repository on record.
func (e *Env) landsOn(q db.Q, agent, branch string) (base, folder string) {
	repos := team.NewRosterOn(q, e.Home).Repos(agent)
	if len(repos) == 0 {
		return gitrun.IntegrationBranch, ""
	}
	for i, repo := range repos {
		if hasBranch(repo, branch) {
			if i == 0 {
				return gitrun.DefaultBranch(repo), ""
			}
			return gitrun.DefaultBranch(repo), repo
		}
	}
	return gitrun.DefaultBranch(repos[0]), ""
}

// hasBranch is whether the repository at repo has branch, its own or origin's copy.
func hasBranch(repo, branch string) bool {
	for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
		if gitrun.Run(repo, "rev-parse", "--verify", "--quiet", ref).RC == 0 {
			return true
		}
	}
	return false
}

// takenFor is whether a branch of that name in one of agent's folders is another task's than tid: it holds a commit not landed that the
// daemon recorded for another task. A branch of tid's own, or one with nothing recorded yet, is carried on from.
func (e *Env) takenFor(q db.Q, agent string, tid int64) func(branch string) bool {
	return func(branch string) bool {
		for _, repo := range team.NewRosterOn(q, e.Home).Repos(agent) {
			if !hasBranch(repo, branch) {
				continue
			}
			for _, ref := range []string{"refs/heads/" + branch, "refs/remotes/origin/" + branch} {
				cs, err := gitrun.Unlanded(repo, ref)
				if err != nil {
					continue
				}
				for _, c := range cs {
					if others, err := db.OthersCommit(q, tid, c); err == nil && others {
						return true
					}
				}
			}
		}
		return false
	}
}

// branchLine is how a story's sub-task's agent is told where to commit it: on branch, made from base, the default branch of its
// repository, in folder when that is another folder of its workspace than its own.
func branchLine(branch, base, folder string) string {
	if folder != "" {
		branch += " in " + folder
	}
	return fmt.Sprintf("Commit on branch %s (made from origin/%s; if it exists, carry on from it)", branch, base)
}
