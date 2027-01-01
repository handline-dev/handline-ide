package taskwrites

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

type finishCopy struct {
	repo, branch, sha, old string
	moved                  string
	node, ref              string
	claim                  int64
	noWork                 bool
	noWorkPass             *finishPass
	unlock                 func()
	skip                   bool
	brought                bool
}

type branchLock struct {
	mu    sync.Mutex
	users int
}

var branchLocks = struct {
	sync.Mutex
	held map[string]*branchLock
}{held: make(map[string]*branchLock)}

func lockFinishBranch(repo, branch string) func() {
	common := gitrun.CommonDir(repo)
	if common == "" {
		common = repo
	}
	key := common + "\x00" + branch
	branchLocks.Lock()
	lock := branchLocks.held[key]
	if lock == nil {
		lock = &branchLock{}
		branchLocks.held[key] = lock
	}
	lock.users++
	branchLocks.Unlock()
	lock.mu.Lock()
	return func() {
		lock.mu.Unlock()
		branchLocks.Lock()
		lock.users--
		if lock.users == 0 {
			delete(branchLocks.held, key)
		}
		branchLocks.Unlock()
	}
}

func (copy *finishCopy) release() {
	if copy != nil && copy.unlock != nil {
		copy.unlock()
	}
}

// runnerFinishCopy uses only work sent on the node holding this claim.
func runnerFinishCopy(c *rpc.Conn, home string, tid int64, named string, takeBranch, needsChange, needsWorkspace bool) (*finishCopy, error) {
	work, ok := c.ForwardWork()
	if !ok {
		return nil, nil
	}
	workspace, err := team.WorkspaceOfAgent(c.Server().DB, c.Caller.Actor())
	if err != nil {
		return nil, err
	}
	site, err := team.SiteOf(c.Server().DB, workspace)
	if err != nil {
		return nil, err
	}
	if site.Machine == work.Node {
		return nil, nil
	}
	current, held, err := db.CurrentTask(c.Server().DB, c.Caller.Actor())
	if err != nil {
		return nil, err
	}
	if !held || current != tid {
		if needsChange {
			return nil, refusal(fmt.Sprintf("run `hl task start T%d`, then try again in a minute", tid))
		}
		return &finishCopy{skip: true}, nil
	}
	if site.Machine != "" && site.Machine != joined.NodeIDOf(home) {
		if needsWorkspace {
			return nil, refusal(fmt.Sprintf("the workspace is on %s and your session is on %s; its commits cannot be recorded from there: ask on the task for a person to move it to the workspace device from its device menu", nodeName(c.Server().DB, site.Machine), nodeName(c.Server().DB, work.Node)))
		}
		return &finishCopy{skip: true}, nil
	}
	if legacyWrongBranch(named, work) {
		return nil, refusal(fmt.Sprintf("branch %s is not checked out on this device: check it out, then finish again", named))
	}
	_, err = startCurrentForFinish(c.Server().DB, c.Caller.Actor(), tid, work.Node)
	if err != nil {
		return nil, err
	}
	if namedCopy(named, work) {
		return bringNamedFinish(c, tid, named, takeBranch, work, c.Server().BringFinish)
	}
	node, heldWork, err := waitFinishCopy(c.CallContext(), c.Server().DB, c.Caller.Actor(), tid, work.Node, work.SHA)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, refusal("this device does not hold the task claim")
	}
	if err != nil {
		return nil, err
	}
	needsStart, err := workrefs.NeedsStart(c.Server().DB, tid)
	if err != nil {
		return nil, err
	}
	if needsStart {
		return nil, elsewhereRefusal(c.Server().DB, tid, node, work.Node)
	}
	if work.SHA == "" && !needsChange && (node == "" || node == work.Node) {
		empty, err := noWorkFinish(c.Server().DB, tid, node)
		if err != nil || empty != nil {
			return empty, err
		}
	}
	if node != work.Node {
		return nil, elsewhereRefusal(c.Server().DB, tid, node, work.Node)
	}
	if why := notCopied(work.SHA, heldWork); why != "" {
		return nil, refusal(nodeName(c.Server().DB, node) + ": " + why)
	}
	sha, repo := heldWork.SHA, heldWork.Folder
	branch := ""
	if takeBranch {
		branch = named
		if branch == "" {
			branch = work.Branch
		}
	}
	copy := &finishCopy{repo: repo, branch: branch, sha: sha, node: node, ref: heldWork.Ref}
	row, err := workrefs.CurrentRow(c.Server().DB, tid)
	if err != nil {
		return nil, err
	}
	copy.claim = row.Claim
	if branch != "" {
		copy.unlock = lockFinishBranch(repo, branch)
	}
	return copy, nil
}

func namedCopy(named string, work rpc.ForwardWork) bool { return named != "" && work.Repo != "" }

func legacyWrongBranch(named string, work rpc.ForwardWork) bool {
	return named != "" && work.Repo == "" && named != work.Branch
}

func bringNamedFinish(c *rpc.Conn, tid int64, named string, takeBranch bool, work rpc.ForwardWork, bring BringFinish) (*finishCopy, error) {
	needsStart, err := workrefs.NeedsStart(c.Server().DB, tid)
	if err != nil {
		return nil, err
	}
	node, _, err := workrefs.ForFinish(c.Server().DB, tid)
	if err != nil {
		return nil, err
	}
	if needsStart || node != work.Node {
		return nil, elsewhereRefusal(c.Server().DB, tid, node, work.Node)
	}
	if work.SHA == "" {
		return nil, refusal(fmt.Sprintf("no branch %s on this device", named))
	}
	claim, _, _, _, err := workrefs.Current(c.Server().DB, tid)
	if err != nil {
		return nil, err
	}
	if bring == nil {
		return nil, refusal("the branch cannot be copied on this device")
	}
	repo, err := bring(c.CallContext(), c.Caller.Actor(), work.Node, work.Repo, tid, claim, work.SHA)
	if err != nil {
		return nil, refusal(err.Error())
	}
	branch := ""
	if takeBranch {
		branch = named
	}
	copy := &finishCopy{repo: repo, branch: branch, sha: work.SHA, node: node, claim: claim, brought: true}
	if branch != "" {
		copy.unlock = lockFinishBranch(repo, branch)
	}
	return copy, nil
}

func noWorkFinish(q db.Q, tid int64, node string) (*finishCopy, error) {
	empty, err := noCurrentCopy(q, tid)
	if err != nil || !empty {
		return nil, err
	}
	pass, err := noRecordedWork(q, tid)
	if err != nil || pass == nil {
		return nil, err
	}
	return &finishCopy{node: node, noWork: true, noWorkPass: pass}, nil
}

func noCurrentCopy(q db.Q, tid int64) (bool, error) {
	row, err := workrefs.CurrentRow(q, tid)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	return err == nil && row.SHA == "" && row.ReportedSHA == "", err
}

// checkCurrent fences a copy read before the write against a task start or move that happened in between.
func (copy *finishCopy) checkCurrent(q db.Q, agent string, tid int64) error {
	if copy == nil || copy.skip {
		return nil
	}
	current, held, err := db.CurrentTask(q, agent)
	if err != nil {
		return err
	}
	if !held || current != tid {
		return refusal(fmt.Sprintf("T%d is no longer your current task: run `hl task start T%d`, then finish again", tid, tid))
	}
	if copy.noWork {
		return copy.checkNoWork(q, tid)
	}
	row, err := workrefs.CurrentRow(q, tid)
	if errors.Is(err, sql.ErrNoRows) {
		return refusal("the task's copied work changed while finishing: try again")
	}
	if err != nil {
		return err
	}
	node, work, err := workrefs.ForFinish(q, tid)
	if err != nil {
		return err
	}
	if row.Claim != copy.claim || node != copy.node || (!copy.brought && (work.Ref != copy.ref || work.SHA != copy.sha || work.Folder != copy.repo)) {
		return refusal("the task's copied work changed while finishing: try again")
	}
	return nil
}

func (copy *finishCopy) checkNoWork(q db.Q, tid int64) error {
	if err := copy.noWorkPass.check(q, tid); err != nil {
		return err
	}
	empty, err := noCurrentCopy(q, tid)
	if err != nil {
		return err
	}
	node, _, err := workrefs.ForFinish(q, tid)
	if err != nil {
		return err
	}
	if !empty || node != copy.node {
		return refusal("the task's copied work changed while finishing: try again")
	}
	return nil
}

// notCopied is why the copy held here is not the commit sha the finishing device named, empty when it is. A copy follows the device's
// report over a direct link alone, and one that failed waits for a new connection or a new commit.
func notCopied(sha string, held workrefs.Row) string {
	const again = ": try again in a minute. If it stays so, the copy needs a direct link (not a relay or cellular), " +
		"and a new commit (git commit --allow-empty) has it copied again"
	switch {
	case sha == "":
		return "the finish names no commit: try again in a minute"
	case held.SHA == "" || held.Folder == "":
		return "its commits are not copied yet" + again
	case held.SHA != sha:
		return fmt.Sprintf("its commits are not copied yet, the copy is at %.10s and this finish at %.10s%s", held.SHA, sha, again)
	case strings.TrimSpace(gitrun.Run(held.Folder, "rev-parse", "--verify", "--quiet", held.Ref+"^{commit}").Stdout) != sha:
		return fmt.Sprintf("the copy of %.10s is gone from the workspace repository: make a new commit (git commit --allow-empty) "+
			"and try again in a minute", sha)
	}
	return ""
}

// elsewhereRefusal says what an agent on here does about a task kept on kept. Only a device a person chose needs a person: any other
// follows the session's next report of its work.
func elsewhereRefusal(q db.Q, tid int64, kept, here string) error {
	unstarted, err := workrefs.NeedsStart(q, tid)
	if err != nil {
		return err
	}
	task, err := db.GetTask(q, tid)
	if err != nil {
		return err
	}
	next := fmt.Sprintf("T%d is not recorded on %s yet: run `hl task start T%d`, then try again in a minute", tid, nodeName(q, here), tid)
	switch {
	case unstarted:
		next = fmt.Sprintf("T%d moved and has not started in a new session: end your turn, then finish it from that session", tid)
	case task != nil && task.DeviceBy.String != "":
		next = fmt.Sprintf("a person keeps T%d on %s and you run on %s: ask on the task for a person to move it here from its device menu", tid, nodeName(q, kept), nodeName(q, here))
	}
	return refusal("this device does not hold the task claim - " + next)
}

func nodeName(q db.Q, node string) string {
	name, _ := db.NodeName(q, node, node)
	return cmp.Or(name, node)
}

func (copy *finishCopy) branchRefusal() error {
	return refusal(fmt.Sprintf("branch %s in the workspace repository is not this task's: finish again with --branch <another name>", copy.branch))
}

func (copy *finishCopy) publish(q db.Q, tid int64, tip string) error {
	if copy == nil || copy.branch == "" || tip == "" {
		return nil
	}
	if !gitrun.PlainBranch(copy.branch) {
		return refusal("the runner reported an invalid branch")
	}
	branchRef := "refs/heads/" + copy.branch
	copy.old = strings.TrimSpace(gitrun.Run(copy.repo, "rev-parse", "--verify", "--quiet", branchRef+"^{commit}").Stdout)
	if copy.old == tip {
		return nil
	}
	if copy.old != "" {
		if gitrun.IsAncestor(copy.repo, tip, copy.old) {
			return nil
		}
		own, err := db.TaskBranchTip(q, tid, copy.repo, copy.branch)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if own != copy.old {
			return copy.branchRefusal()
		}
		if strings.Contains(gitrun.Run(copy.repo, "worktree", "list", "--porcelain").Stdout, "branch "+branchRef+"\n") {
			return refusal("the workspace branch is checked out here")
		}
	}
	old := copy.old
	if old == "" {
		old = strings.Repeat("0", len(tip))
	}
	if gitrun.Run(copy.repo, "update-ref", branchRef, tip, old).RC != 0 {
		return copy.branchRefusal()
	}
	copy.moved = tip
	return nil
}

func (copy *finishCopy) undo() {
	if copy == nil || copy.branch == "" || copy.moved == "" {
		return
	}
	ref := "refs/heads/" + copy.branch
	if copy.old == "" {
		gitrun.Run(copy.repo, "update-ref", "-d", ref, copy.moved)
		return
	}
	gitrun.Run(copy.repo, "update-ref", ref, copy.old, copy.moved)
}
