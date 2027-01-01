package runner

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// handoffHold is the ref of ours that keeps the tip of a task's handed-off branch in the repository, removed with the task.
func handoffHold(task int64) string { return fmt.Sprintf("refs/handline/handoff/%d", task) }

// workFetchBranch is runner.work.fetch for the branch a handoff recorded: the main computer's exact tip is held in repo under a ref of ours,
// and refs/heads/<branch> is set to it when the branch is absent, behind the tip, or still where an earlier bring left it. A branch checked
// out in a worktree, or holding commits of its own, is left, and the answer says the branch there differs.
func (r *Runner) workFetchBranch(p map[string]any, repo string) (any, error) {
	task, ok := rpc.AsInt(p["handoff_task"])
	branch, _ := p["branch"].(string)
	tip, _ := p["tip"].(string)
	if !ok || task <= 0 || !workbundle.ObjectName(tip) || !gitrun.PlainBranch(branch) {
		return nil, rpc.BadRequestError("handoff_task, branch and tip name the branch to bring", "tip", rpc.InvalidParams)
	}
	r.workFetching.Lock()
	defer r.workFetching.Unlock()
	defer func() { r.workFetchVersion++ }()
	ours := handoffHold(task)
	before := revision(repo, ours) // where an earlier bring of this task left the branch
	if !holds(repo, tip) {
		if _, err := r.takeBundle(repo, ours, workbundle.HandoffRef(task), fmt.Sprintf("handoff %d", task), map[string]any{"handoff_task": task, "tip": tip}, nil); err != nil {
			return nil, err
		}
		if !holds(repo, tip) {
			return nil, rpc.Refused("the main computer's copy does not reach "+tip, "fetch", "")
		}
	}
	if out := gitrun.RunTimeout(repo, workbundle.Limit, "update-ref", ours, tip); out.RC != 0 {
		return nil, rpc.Refused("the tip could not be held: "+strings.TrimSpace(out.Stderr), "fetch", "")
	}
	return map[string]any{"have": true, "branch": r.setBranch(repo, branch, tip, before)}, nil
}

// Answers of setBranch.
const (
	branchSet  = "set"  // refs/heads/<branch> is at the tip now
	branchLeft = "left" // the branch here holds commits of its own, or is checked out: the tip is held, the branch differs
)

// setBranch sets refs/heads/<branch> to tip when it is absent, at the tip, behind it, or where the last bring left it (before), unless a
// worktree has it checked out.
func (r *Runner) setBranch(repo, branch, tip, before string) string {
	ref := "refs/heads/" + branch
	current := revision(repo, ref)
	if current == tip {
		return branchSet
	}
	behind := current == "" || current == before || gitrun.RunTimeout(repo, workbundle.Limit, "merge-base", "--is-ancestor", current, tip).RC == 0
	if !behind || strings.Contains(gitrun.RunTimeout(repo, workbundle.Limit, "worktree", "list", "--porcelain").Stdout, "branch "+ref+"\n") {
		return branchLeft
	}
	if out := gitrun.RunTimeout(repo, workbundle.Limit, "update-ref", ref, tip); out.RC != 0 {
		return branchLeft
	}
	return branchSet
}

// revision is the commit ref names in repo, "" when it names none.
func revision(repo, ref string) string {
	return strings.TrimSpace(gitrun.RunTimeout(repo, workbundle.Limit, "rev-parse", "--verify", "--quiet", ref+"^{commit}").Stdout)
}
