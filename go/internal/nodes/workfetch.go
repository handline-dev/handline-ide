package nodes

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
)

// WorkFetchWait is how long runner.work.fetch may take: it reads a bundle over the link, piece by piece.
const WorkFetchWait = 10 * time.Minute

// WorkFetch has the runner node hold the commit sha of the claim ref ref in its repository at repo (runner.work.fetch), so a task that
// moved there can start at it. why is "" when it does; else the hold's words for the start to wait on: the commit comes only over a direct
// link, and a machine that cannot reach one, or fails to read it, is waited for, never started from another commit.
func (r *Registry) WorkFetch(node, repo, ref, sha string) (why string) {
	_, err := r.callWithin(node, "runner.work.fetch", map[string]any{"repo": repo, "ref": ref, "sha": sha}, WorkFetchWait)
	if err == nil {
		return ""
	}
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod:
		return r.nodeName(node) + " runs an older Handline that cannot bring the commits of a moved task; update it"
	case errors.As(err, &re) && re.Code == "refused" && re.Data["gate"] != "link":
		return re.Message // it cannot bring them, and waiting will not change that
	}
	return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: waitingForCommits(ref)}.Text()
}

// WorkFetchEdits tries once to bring an optional snapshot; failure never holds the start.
func (r *Registry) WorkFetchEdits(node, repo, ref, sha, base string) error {
	_, err := r.callWithin(node, "runner.work.fetch", map[string]any{"repo": repo, "ref": ref, "sha": sha, "base": base}, time.Minute)
	return err
}

// waitingForCommits is the clause a start waits on for the commits of the task ref belongs to.
func waitingForCommits(ref string) string {
	task, _, _ := strings.Cut(strings.TrimPrefix(ref, workrefs.Prefix), "-")
	if _, err := strconv.ParseInt(task, 10, 64); err != nil {
		return "waiting for a direct link to the main computer to bring the task's commits"
	}
	return fmt.Sprintf("waiting for a direct link to the main computer to bring T%s's commits", task)
}

// WorkFetchBranch has the runner node hold the tip of the branch a handoff recorded for task, in its repository at repo, and set the branch
// there when that loses nothing (runner.work.fetch). why is "" when it does; else the hold's words for the delivery to wait on, as WorkFetch
// says them for a moved task.
func (r *Registry) WorkFetchBranch(node, repo string, task int64, branch, tip string) (why string) {
	_, err := r.callWithin(node, "runner.work.fetch", map[string]any{"repo": repo, "handoff_task": task, "branch": branch, "tip": tip}, WorkFetchWait)
	if err == nil {
		return ""
	}
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod:
		return r.nodeName(node) + " runs an older Handline that cannot bring the commits of a handed-off task; update it"
	case errors.As(err, &re) && re.Code == "refused" && re.Data["gate"] != "link":
		return re.Message
	}
	return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: fmt.Sprintf("waiting for a direct link to the main computer to bring T%d's branch", task)}.Text()
}
