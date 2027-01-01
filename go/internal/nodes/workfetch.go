package nodes

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
)

// WorkFetchWait is how long runner.work.fetch may take: it reads a bundle over the link, piece by piece.
const WorkFetchWait = 10 * time.Minute

// WorkFetch has the runner node hold the commit sha of the claim ref ref in its repository at repo (runner.work.fetch), so a task that
// moved there can start at it. why is "" when it does; else the hold's words for the start to wait on: the commit comes only over a direct
// link, and a machine that cannot reach one, or fails to read it, is waited for, never started from another commit.
func (r *Registry) WorkFetch(node, repo, ref, sha string) (why string) {
	why, _ = r.fetchWhy(node, map[string]any{"repo": repo, "ref": ref, "sha": sha}, "moved", waitingForCommits(ref))
	return why
}

// fetchWhy asks node for runner.work.fetch with params and is the words a start or a delivery waits on when it fails ("" for none): an older
// runner, a refusal that waiting will not change, or the wait for a direct link. kind names the task for the older runner's words, wait is
// the clause that says what the link is waited for.
func (r *Registry) fetchWhy(node string, params map[string]any, kind, wait string) (why string, got map[string]any) {
	got, err := r.callWithin(node, "runner.work.fetch", params, WorkFetchWait)
	if err == nil {
		return "", got
	}
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod:
		return r.nodeName(node) + " runs an older Handline that cannot bring the commits of a " + kind + " task; update it", nil
	case errors.As(err, &re) && re.Code == "refused" && re.Data["gate"] != "link":
		return re.Message, nil // it cannot bring them, and waiting will not change that
	}
	return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: wait}.Text(), nil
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
func (r *Registry) WorkFetchBranch(node, repo string, task int64, branch, tip string) (why string, left bool) {
	params := map[string]any{"repo": repo, "handoff_task": task, "branch": branch, "tip": tip}
	why, got := r.fetchWhy(node, params, "handed-off", fmt.Sprintf("waiting for a direct link to the main computer to bring T%d's branch", task))
	answer, _ := got["branch"].(string)
	return why, answer == "left"
}

// UpdateCLI has the runner node update the vendor's CLI it starts, the way it was installed there (runner.cli.update). The runner reads the
// version before and after and says how it ended; why is the words for an older runner that cannot, or for a link that failed.
func (r *Registry) UpdateCLI(node, vendor string) (res cliupdate.Result, why string) {
	return r.changeCLI(node, vendor, "runner.cli.update")
}

// InstallCLI asks a supported runner to install a missing vendor CLI.
func (r *Registry) InstallCLI(node, vendor string) (cliupdate.Result, string) {
	if why := r.WireWhy(node, runner.WireCLIInstall, "install a CLI"); why != "" {
		return cliupdate.Result{}, why
	}
	return r.changeCLI(node, vendor, "runner.cli.install")
}

func (r *Registry) changeCLI(node, vendor, method string) (res cliupdate.Result, why string) {
	got, err := r.callWithin(node, method, map[string]any{"vendor": vendor}, cliupdate.Timeout+time.Minute)
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod:
		return res, r.nodeName(node) + " runs an older Handline that cannot perform this CLI action; update Handline there first"
	case err != nil:
		r.log("nodes: %s: the update of %s could not be asked: %v", node, vendor, err)
		return res, "The update could not be asked of " + r.nodeName(node)
	}
	res.Before, _ = got["before"].(string)
	res.After, _ = got["after"].(string)
	res.Failed, _ = got["failed"].(bool)
	reason, _ := got["reason"].(string)
	res.Reason = cliupdate.Clean(reason) // a person reads it in the list: cleaned as the output is
	res.Command, _ = got["command"].(string)
	output, _ := got["output"].(string)
	res.Output = cliupdate.Clean(output) // cleaned again here: what a runner sends is never trusted to be clean
	return res, ""
}
