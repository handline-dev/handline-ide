package taskwrites

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/landok"
)

// A task's change is what the daemon reads at its finish (a handoff to the land_by agent, a done) and records (db.RecordTaskChange): the
// branch the finishing agent has checked out in its worktree, or the one it names, and that branch's commits off the default branch,
// less those recorded for another task, so work stacked on another task's is its own alone. A read that finds no commit of the task's
// keeps the change recorded before.

// finishRead is a finish's change as read before its write.
type finishRead struct {
	repo    string // the folder of the agent's workspace it was read in (the one its worktree is of), kept with the record
	dir     string // where git was asked: the agent's worktree, else repo
	branch  string // the branch read; "" for a detached head
	head    string // the head that was read, even when its task's last commit is earlier
	hasWork bool   // the head has commits off the default branch
	change  gitrun.Change
	commits []gitrun.AuthoredCommit // the task's own commits of the change, oldest first: what is recorded
	// a done's: names, it names its work (a sha, a commit or a branch), so it records the change; branch, it names the branch
	names, branchNamed bool
	// tipOnly: a handoff that does not go to the land_by agent keeps only the branch and its
	// own tip, so the branch's work is known to this task when the task closes; change holds nothing else.
	tipOnly bool
}

// what is how a line names what was read: the branch, or the detached head, in its folder.
func (f finishRead) what() string {
	b := "the detached head"
	if f.branch != "" {
		b = "branch " + f.branch
	}
	return b + " in " + f.dir
}

// record is the change kept for task tid; nil when the read found none of its commits.
func (f finishRead) record(tid int64) *db.RecordedChange {
	if len(f.commits) == 0 {
		return nil
	}
	return &db.RecordedChange{Task: tid, Repo: f.repo, Branch: f.branch, Base: f.change.Base, Tip: f.change.Tip, Content: f.change.ID, Commits: f.commits}
}

// keep records the change read for task tid in tx, when it found commits of the task's.
func (f finishRead) keep(tx *sql.Tx, tid int64) error {
	if f.tipOnly {
		return db.RecordTaskChange(tx, db.RecordedChange{Task: tid, Repo: f.repo, Branch: f.branch, Tip: f.change.Tip, BranchOnly: true}, time.Now().Unix())
	}
	if r := f.record(tid); r != nil {
		return db.RecordTaskChange(tx, *r, time.Now().Unix())
	}
	return nil
}

// readTip is the branch agent has checked out and the tip of its own commits on it, for a finish that records no change: the zero
// finishRead when it works on no branch, on the default branch, or has no commit of the task's.
func readTip(q db.Q, home, agent string, tid int64, copy *finishCopy) (finishRead, error) {
	if copy != nil && copy.skip {
		return finishRead{}, nil
	}
	repos := team.NewRoster(home).Repos(agent)
	if len(repos) == 0 && copy == nil {
		return finishRead{}, nil
	}
	f, err := readFinishCopy(q, agent, tid, repos, "", copy)
	if err != nil {
		return finishRead{}, err
	}
	if f.branch == "" || f.change.Tip == "" || f.branch == gitrun.BaseOf(f.dir).Branch {
		return finishRead{}, nil
	}
	return finishRead{repo: f.repo, dir: f.dir, branch: f.branch, head: f.head, hasWork: f.hasWork, change: gitrun.Change{Branch: f.branch, Tip: f.change.Tip}, tipOnly: true}, nil
}

func readFinishCopy(q db.Q, agent string, tid int64, repos []string, branch string, copy *finishCopy) (finishRead, error) {
	if copy == nil {
		return readFinish(q, agent, tid, repos, branch)
	}
	if copy.noWork {
		return finishRead{}, nil
	}
	f := finishRead{repo: copy.repo, dir: copy.repo, branch: copy.branch, head: copy.sha}
	if gitrun.Run(copy.repo, "cat-file", "-e", copy.sha+"^{commit}").RC != 0 {
		return f, fmt.Errorf("the copied commit cannot be read in %s", copy.repo)
	}
	all, err := gitrun.Unlanded(copy.repo, copy.sha)
	if err != nil {
		return f, err
	}
	f.hasWork = len(all) > 0
	f.change, f.commits, err = gitrun.ChangeOfOwn(copy.repo, copy.sha, "", all, ownOf(q, tid))
	f.change.Branch = copy.branch
	return f, err
}

// readFinish reads task tid's change for agent's finish from the folders of its workspace (repos, its own first): branch when it names
// one, found in the folder of the agent's worktree first; else the branch checked out in that worktree; else the head of its own folder.
func readFinish(q db.Q, agent string, tid int64, repos []string, branch string) (finishRead, error) {
	if len(repos) == 0 {
		return finishRead{}, fmt.Errorf("you have no repo set")
	}
	repo, dir := repos[0], repos[0]
	recorded, _ := db.RecordedWorktree(q, agent) // none read: the folder's own head
	if wt := handoff.WorktreePath(recorded); wt != "" {
		repo, dir = wt, wt
		for _, r := range repos {
			if gitrun.CommonDir(r) == gitrun.CommonDir(wt) {
				repo = r
				break
			}
		}
	}
	rev := "HEAD"
	if branch != "" {
		rev = "refs/heads/" + branch
		found := gitrun.Run(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}").RC == 0
		for _, r := range repos {
			if found {
				break
			}
			if found = gitrun.Run(r, "rev-parse", "--verify", "--quiet", rev+"^{commit}").RC == 0; found {
				repo, dir = r, r
			}
		}
		if !found {
			return finishRead{repo: repo, dir: dir, branch: branch}, fmt.Errorf("no branch %s in %s", branch, strings.Join(repos, ", "))
		}
	} else {
		branch = strings.TrimSpace(gitrun.Run(dir, "symbolic-ref", "--short", "-q", "HEAD").Stdout)
	}
	f := finishRead{repo: repo, dir: dir, branch: branch}
	head := strings.TrimSpace(gitrun.Run(dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}").Stdout) // once: a commit made meanwhile is not half read
	if head == "" {
		head = rev
	}
	all, err := gitrun.Unlanded(dir, head)
	if err != nil {
		return f, err
	}
	f.head, f.hasWork = head, len(all) > 0
	f.change, f.commits, err = gitrun.ChangeOfOwn(dir, head, "", all, ownOf(q, tid))
	f.change.Branch = branch
	return f, err
}

// fromRecord is f with the task's recorded change in place of what it read, its commits left out so nothing is recorded again: the
// change a later finish stands on when its read finds none of the task's commits (the agent left the branch), or a done by another agent
// than the one who made it; f as it was when none is recorded or its tip is not in the folder.
func (f finishRead) fromRecord(q db.Q, tid int64) finishRead {
	rec, err := db.TaskChangeOf(q, tid)
	if err != nil || rec == nil || rec.Tip == "" || f.dir == "" {
		return f
	}
	c, err := gitrun.ChangeAt(f.dir, rec.Tip)
	if err != nil {
		return f
	}
	c.Branch = rec.Branch
	return finishRead{repo: f.repo, dir: f.dir, branch: rec.Branch, head: f.head, hasWork: f.hasWork, change: c, names: f.names, branchNamed: f.branchNamed}
}

// movedRecordedTip checks a fallback to a recorded change: it has a tip but no commits to record.
func (f finishRead) movedRecordedTip() string {
	if len(f.commits) != 0 || f.change.Tip == "" || f.branch == "" {
		return ""
	}
	ref := "refs/heads/" + f.branch + "^{commit}"
	resolved := gitrun.Run(f.dir, "rev-parse", "--verify", "--quiet", ref)
	tip := strings.TrimSpace(resolved.Stdout)
	if resolved.RC != 0 || tip == f.change.Tip {
		return ""
	}
	return tip
}

// ownOf is whether a commit is task tid's to record: not one recorded for another task. What cannot be read counts as its own.
func ownOf(q db.Q, tid int64) func(gitrun.AuthoredCommit) bool {
	return func(c gitrun.AuthoredCommit) bool {
		others, err := db.OthersCommit(q, tid, c)
		return err != nil || !others
	}
}

// otherWorkRefusal prevents a runner finish from falling back to an older change when its head contains only another task's work.
func (f finishRead) otherWorkRefusal(q db.Q, tid int64) error {
	if !f.hasWork || len(f.commits) != 0 {
		return nil
	}
	commits, err := gitrun.Unlanded(f.dir, f.head)
	if err != nil {
		return err
	}
	for _, commit := range commits {
		other, err := db.OthersCommit(q, tid, commit)
		if err != nil {
			return err
		}
		if other {
			owner, err := db.OtherCommitTask(q, tid, commit)
			if err != nil {
				return err
			}
			return refusal(fmt.Sprintf("the work is recorded for T%d: check out this task's work, then finish again", owner))
		}
	}
	return nil
}

// checkCommitClaims repeats the ownership check in the finish transaction.
func (f finishRead) checkCommitClaims(q db.Q, tid int64) error {
	if f.tipOnly {
		return nil
	}
	for _, commit := range f.commits {
		other, err := db.OthersCommit(q, tid, commit)
		if err != nil {
			return err
		}
		if other {
			owner, err := db.OtherCommitTask(q, tid, commit)
			if err != nil {
				return err
			}
			return refusal(fmt.Sprintf("the work is recorded for T%d: check out this task's work, then finish again", owner))
		}
	}
	return nil
}

// readLanded is the change of a done that names landed, a commit on the default branch, when the agent's branch holds none of its own:
// what this clone's push that brought landed added (gitrun.PushedBefore), less what another task recorded; the zero finishRead when the
// push cannot be told, or the task already has a change recorded.
func readLanded(q db.Q, tid int64, repo, landed string) finishRead {
	if have, err := db.TaskChangeOf(q, tid); err != nil || have != nil {
		return finishRead{}
	}
	before := gitrun.PushedBefore(repo, landed)
	if before == "" {
		return finishRead{}
	}
	all, err := gitrun.Between(repo, before, landed)
	if err != nil {
		return finishRead{}
	}
	f := finishRead{repo: repo, dir: repo, branch: gitrun.BaseOf(repo).Branch}
	if f.change, f.commits, err = gitrun.ChangeOfOwn(repo, landed, before, all, ownOf(q, tid)); err != nil {
		return finishRead{}
	}
	f.change.Branch = f.branch
	return f
}

// finishRepos are the folders agent's finish is read in: its workspace's, its own first, then repo when it names another.
func finishRepos(home, agent, repo string) []string {
	repos := team.NewRoster(home).Repos(agent)
	if repo != "" && !slices.Contains(repos, repo) {
		repos = append(repos, repo)
	}
	return repos
}

// branchParam is the branch a finish names as its change (branch), "" for the one the agent has checked out.
func branchParam(p map[string]any) (string, error) {
	b, err := optText(p, "branch")
	if err == nil && b != "" && !gitrun.PlainBranch(b) {
		err = rpc.BadParam("branch is a branch name", "branch")
	}
	return b, err
}

// finishScreen is the change of by's handoff of task tid to `to` (readScreen), with the branch p names: refused when it names one with no
// finish to read it for or one that is not there, and when the change's commits redo each other where the workspace keeps fold_required.
func finishScreen(q db.Q, home, by string, tid int64, to string, p map[string]any, copy *finishCopy) (screenRead, error) {
	branch, err := branchParam(p)
	if err != nil {
		return screenRead{}, err
	}
	s := readScreen(q, home, by, tid, to, branch, copy)
	switch {
	case s.blocked:
		return s, refusal(s.why)
	case copy != nil && s.unread:
		return s, refusal(s.why)
	case branch != "" && !s.read:
		return s, rpc.BadParam("branch goes with a finish: the handoff to the land_by agent, or hl task done", "branch")
	case branch != "" && s.unread:
		return s, refusal(s.why)
	case s.read && !s.unread && s.change.Tip == "" && gated(q, tid):
		return s, refusal(fmt.Sprintf("the daemon read %s: it holds no commits of T%d off the default branch, and none is recorded for it, so no "+
			"OK could be bound to its work: hand it off with the work's branch checked out, or name it with --branch", s.found.what(), tid))
	}
	if tip := s.found.movedRecordedTip(); tip != "" {
		if branch != "" {
			return s, refusal(fmt.Sprintf("branch %s has none of this task's commits", branch))
		}
		return s, refusal(fmt.Sprintf("your worktree has none of this task's commits; branch %s is now at %s: hand off with --branch %s",
			s.found.branch, tip, s.found.branch))
	}
	if why := foldRefusal(q, tid, s); why != "" {
		return s, refusal(why)
	}
	return s, nil
}

// readDone reads task tid's change for by's done, before its write: when the done names its work (a sha, a commit or the branch p names)
// or answers from it (answers), from the folders of by's workspace and repo, the one the done names; a done of a commit landed whose
// branch holds none of the task's commits reads what the push that landed it added (readLanded). A person's done reads nothing. readErr
// is why the change could not be read; refused, a bad branch or one that cannot be read.
func readDone(q db.Q, home, by string, tid int64, repo string, p map[string]any, answers bool, in DoneIn, copy *finishCopy) (f finishRead, readErr, refused error) {
	if copy != nil && copy.skip {
		return f, nil, nil
	}
	branch, err := branchParam(p)
	if err != nil {
		return f, nil, err
	}
	names := in.Sha != "" || in.Commit != "" || branch != ""
	if copy != nil && branch == "" {
		names = runnerDoneNamesHead(in, copy.sha)
		if !names && in.looked != nil && in.looked.full != "" {
			f = readLanded(q, tid, in.Repo, in.looked.full)
			f.names = true
			return f, nil, nil
		}
		if !names && !answers {
			f, readErr = readTip(q, home, by, tid, copy)
			if readErr != nil {
				return f, readErr, refusal(readErr.Error())
			}
			return f, nil, nil
		}
	}
	if actor.IsPerson(by) || !names && !answers {
		return f, nil, nil
	}
	f, readErr = readFinishCopy(q, by, tid, finishRepos(home, by, repo), branch, copy)
	if (branch != "" || copy != nil) && readErr != nil {
		return f, readErr, refusal(readErr.Error())
	}
	f.names, f.branchNamed = names, branch != "" || copy != nil && names
	if copy != nil && names {
		if err := f.otherWorkRefusal(q, tid); err != nil {
			return f, nil, err
		}
	}
	if branch == "" && copy == nil && readErr == nil {
		if kept := f.fromRecord(q, tid); kept.change.Tip != "" { // a change recorded before stands: the done is not the finish that made it
			return kept, nil, nil
		}
	}
	if readErr == nil && len(f.commits) == 0 && in.looked != nil && in.looked.full != "" {
		f = readLanded(q, tid, in.Repo, in.looked.full)
		f.names = names
	}
	return f, readErr, nil
}

func runnerDoneNamesHead(in DoneIn, sha string) bool {
	if in.looked == nil || sha == "" {
		return false
	}
	if in.looked.full != "" {
		return in.looked.full == sha
	}
	return in.looked.commitFull == sha
}

// keepDone records the change a done of task tid read, when the done names its work: when it names its branch, or the task has no change
// recorded yet, so a done by another agent than the one who made the work (its land_by agent's) keeps the change its finish recorded.
func (f finishRead) keepDone(tx *sql.Tx, tid int64) error {
	if f.tipOnly {
		return f.keep(tx, tid)
	}
	if !f.names {
		return nil
	}
	if !f.branchNamed {
		if have, err := db.TaskChangeOf(tx, tid); err != nil || have != nil {
			return err
		}
	}
	return f.keep(tx, tid)
}

// gated is whether the workspace of task tid's owner keeps the land check (landok.Gated): only an OK bound to a change lets its push
// through, so a finish must name one.
func gated(q db.Q, tid int64) bool {
	rules, err := rulesOf(q, tid)
	return err == nil && landok.Gated(rules)
}
