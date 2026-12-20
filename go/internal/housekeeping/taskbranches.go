package housekeeping

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
)

const (
	// TaskBranchesEvery is how often closed tasks' branches are looked for; RescueEvery how often the rescue branches are.
	TaskBranchesEvery = int64(600)
	RescueEvery       = int64(3600)
	// UnlandedKeep is how long a task closed without landing keeps its branches, so a reopen finds them; RescueKeep how long a rescue
	// branch the daemon made stays after the date in its name.
	UnlandedKeep = int64(14 * 24 * 3600)
	RescueKeep   = int64(30 * 24 * 3600)
)

// TaskBranches removes closed tasks' recorded branches (db.TaskBranch), here and on origin: a landed task's (every recorded commit on
// the default branch, gitrun.Matched) at once, others UnlandedKeep after closing; rescue branches RescueKeep after their date.
// A branch stays while checked out, while an open task recorded it, and while it holds a commit no removable task recorded (db.ClosedCommits).
// Origin's copy goes only as just read (--force-with-lease), as the assignee's person's GitHub, waiting while none is connected here. A
// reopened task's branch is made again here from the tip removed. A level trigger; its git runs off the tick, marks written next Check.
type TaskBranches struct {
	Home string
	Log  func(string)

	checked, rescued int64
	mu               sync.Mutex
	running          bool
	done             []removal
	restored         []db.TaskBranch
	held             map[string]bool // what was logged as staying, said once
}

// removal is what a pass removed of a task's branch: the tip it removed ("" for none) and whether nothing of it is left.
type removal struct {
	b    db.TaskBranch
	tip  string
	gone bool
}

// Check writes what the last pass did, then starts the next one off the tick: the reopened tasks' branches to make again, and, when
// one is due, the removal.
func (s *TaskBranches) Check(q db.Q, now int64) error {
	s.mu.Lock()
	done, restored, running := s.done, s.restored, s.running
	s.done, s.restored = nil, nil
	s.mu.Unlock()
	for _, r := range done {
		if err := db.MarkTaskBranchRemoved(q, r.b, r.tip, r.gone, now); err != nil {
			return err
		}
	}
	for _, b := range restored {
		if err := db.ClearTaskBranchRemoved(q, b); err != nil {
			return err
		}
	}
	if running {
		return nil
	}
	back, err := db.ReopenedTaskBranches(q)
	if err != nil {
		return err
	}
	var work []repoWork
	if s.checked == 0 || now-s.checked >= TaskBranchesEvery {
		s.checked = now
		rescue := now-s.rescued >= RescueEvery
		if rescue {
			s.rescued = now
		}
		if work, err = s.plan(q, now, rescue); err != nil {
			return err
		}
	}
	if len(work) == 0 && len(back) == 0 {
		return nil
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	go func() {
		restored := s.restore(back)
		var out []removal
		for _, w := range work {
			out = append(out, w.run(s, now)...)
		}
		s.mu.Lock()
		s.done, s.restored, s.running = append(s.done, out...), append(s.restored, restored...), false
		s.mu.Unlock()
	}()
	return nil
}

// restore makes each reopened task's removed branch again here from the tip removed, when it is gone: those it is back for. One in a
// folder that cannot be reached now, or whose tip cannot be made a branch again, waits.
func (s *TaskBranches) restore(back []db.TaskBranch) []db.TaskBranch {
	var out []db.TaskBranch
	for _, b := range back {
		if !gitrun.IsDir(b.Repo) {
			continue
		}
		tip := b.RemovedTip
		if tip == "" {
			tip = b.Tip
		}
		if localTip(b.Repo, b.Branch) == "" && tip != "" {
			if r := gitrun.Run(b.Repo, "branch", "--no-track", b.Branch, tip); r.RC != 0 {
				s.holdOnce(b.Repo, "reopened "+b.Branch, fmt.Sprintf("not made again at %s: %s", tip, strings.TrimSpace(r.Stderr)))
				continue
			}
			s.Log(fmt.Sprintf("task branches: %s of reopened T%d made again at %s", b.Branch, b.Task, tip))
		}
		out = append(out, b)
	}
	return out
}

// candidate is a closed task's branch a pass may remove: due, or once its task landed.
type candidate struct {
	b   db.TaskBranch
	due bool
	env origin
}

// origin is how a pass reaches origin as one person: the environment its git runs in, ok false while they have not connected GitHub here.
type origin struct {
	who string
	env []string
	ok  bool
}

// repoWork is one folder's part of a pass.
type repoWork struct {
	repo     string
	branches []candidate
	closed   db.ClosedCommits
	rescue   bool
	rescueAs origin
}

// plan reads from the board what a pass does, folder by folder.
func (s *TaskBranches) plan(q db.Q, now int64, rescue bool) ([]repoWork, error) {
	kept, err := s.candidates(q, now)
	if err != nil {
		return nil, err
	}
	var closed db.ClosedCommits
	if len(kept) > 0 {
		if closed, err = db.ClosedTaskCommits(q, now-UnlandedKeep); err != nil {
			return nil, err
		}
	}
	byRepo := map[string]*repoWork{}
	var order []string
	add := func(repo string) *repoWork {
		if byRepo[repo] == nil {
			byRepo[repo] = &repoWork{repo: repo, closed: closed}
			order = append(order, repo)
		}
		return byRepo[repo]
	}
	for _, c := range kept {
		if !c.due && len(closed.Recent[c.b.Task]) == 0 {
			continue // nothing recorded to tell it landed: it waits out UnlandedKeep
		}
		w := add(c.b.Repo)
		w.branches = append(w.branches, c)
	}
	if rescue {
		machine, err := team.MachinePerson(q, joined.NodeIDOf(s.Home))
		if err != nil {
			return nil, err
		}
		as := s.originAs(q, machine)
		for _, repo := range worktreeprune.Repos(s.Home) {
			add(repo)
		}
		for _, w := range byRepo {
			w.rescue, w.rescueAs = true, as
		}
	}
	out := make([]repoWork, 0, len(order))
	for _, repo := range order {
		out = append(out, *byRepo[repo])
	}
	return out, nil
}

// candidates are the closed tasks' branches not held by an open task that are due, or whose task is done and may have landed, each with
// how origin is reached as its assignee's person.
func (s *TaskBranches) candidates(q db.Q, now int64) ([]candidate, error) {
	closed, err := db.ClosedTaskBranches(q)
	if err != nil {
		return nil, err
	}
	held, err := db.HeldTaskBranches(q)
	if err != nil {
		return nil, err
	}
	envs := map[string]origin{}
	var out []candidate
	for _, b := range closed {
		c := candidate{b: b, due: now-b.ClosedAt >= UnlandedKeep}
		if held[b.Repo][b.Branch] || !c.due && !b.Done {
			continue
		}
		person, err := addr.OwnerOf(q, b.Owner)
		if err != nil {
			return nil, err
		}
		if _, ok := envs[person]; !ok {
			envs[person] = s.originAs(q, person)
		}
		c.env = envs[person]
		out = append(out, c)
	}
	return out, nil
}

// protocols are the transports the sweep's git may use (GIT_ALLOW_PROTOCOL): never ext::, which runs a command.
var protocols = []string{"https", "ssh", "git", "file"}

// originAs is how person reaches origin from this machine (github.SeatOf): their connected GitHub, the machine's own git when it is
// theirs, and not at all when they have not connected GitHub on a machine of another's.
func (s *TaskBranches) originAs(q db.Q, person string) origin {
	machine, err := team.MachinePerson(q, joined.NodeIDOf(s.Home))
	if err != nil {
		return origin{who: person}
	}
	seat, err := github.SeatOf(s.Home, person, machine)
	if err != nil || seat.Env["GH_CONFIG_DIR"] == github.NotConnected(s.Home) {
		return origin{who: person}
	}
	return origin{who: person, env: seat.Environ(append(os.Environ(), append(gitrun.NoPrompts(protocols), "LC_ALL=C")...)), ok: true}
}

// holdOnce logs why branch in repo stays, once per daemon run.
func (s *TaskBranches) holdOnce(repo, branch, why string) {
	s.mu.Lock()
	if s.held == nil {
		s.held = map[string]bool{}
	}
	said := s.held[repo+"\x00"+branch]
	s.held[repo+"\x00"+branch] = true
	s.mu.Unlock()
	if !said {
		s.Log(fmt.Sprintf("task branches: %s in %s stays: %s", branch, repo, why))
	}
}
