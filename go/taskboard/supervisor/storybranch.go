package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

// landsOn is the default branch of the repository agent works in, which a branch for its work is made from; gitrun's guess when it
// has no repository on record.
func (e *Env) landsOn(q db.Q, agent string) string {
	if repo := team.NewRosterOn(q, e.Home).RepoOf(agent); repo != "" {
		return gitrun.DefaultBranch(repo)
	}
	return gitrun.IntegrationBranch
}

// branchLine is how a story's sub-task's agent is told where to commit it: on branch, made from base, its repository's default branch.
func branchLine(branch, base string) string {
	return fmt.Sprintf("Commit on branch %s (made from origin/%s; if it exists, carry on from it)", branch, base)
}
