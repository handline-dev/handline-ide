package wsmove

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// cloneWait is how long a move waits on one clone on the target: the clone's own limit and the call's way there and back.
const cloneWait = projectdir.CloneWait

// moveOffline moves w off from, a machine offline, to to: no turn there can end, so none is waited on. Each of w's folders is cloned
// on to at the same path from the remote from last said it has; one with none stays behind and is named, and a main folder with none
// is refused, as its only copy is on from. Once cloned, the workspace's machine is set and its agents' sessions on from are taken
// back, each task in progress given a comment naming its branch's last pushed commit; their next sessions start on to. Nothing on from
// is removed: when it comes back, its sessions of w stop and their unpushed work goes to rescue branches, as a reclaim's do.
func (m *Mover) moveOffline(w team.MovingWorkspace, from, to, fromName, toName string, s start) (said string, err error) {
	if err := m.cannotTake(to, toName, w.Name); err != nil {
		return "", err
	}
	dst, err := m.machine(to)
	if err != nil {
		return "", rpc.Refused(toName+" is offline: "+w.Name+" can move there when it is back.", "state", "")
	}
	folders, err := team.FoldersOf(w.Folder, w.AddedFolders)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return !filepath.IsAbs(f) }) {
		return "", rpc.Refused(w.Name+" has no folder to move.", "state", "")
	}
	origins, err := team.OriginsOf(m.DB, w.ID)
	if err != nil {
		return "", err
	}
	if origins[folders[0]] == "" {
		return "", rpc.Refused(fmt.Sprintf("%s has no remote: its only copy is on %s.", w.Name, fromName), "state", "")
	}
	agents, err := m.agentsOf(w.ID)
	if err != nil {
		return "", err
	}
	begun, err := m.begin(w.ID, from, to, s)
	if err != nil {
		return "", err
	}
	if !begun {
		return "", rpc.Refused(w.Name+" is moving already.", "state", "")
	}
	defer m.end(w.ID)
	defer func() { m.closeRecord(w.ID, err) }()
	key := actor.Key(actor.Workspace, w.ID)
	if !m.holdWorkspace(key, fmt.Sprintf("%s is moving to %s", w.Name, toName)) {
		return "", rpc.Refused(w.Name+" has an agent moving a task.", "state", "")
	}
	defer m.Unhold(key)
	m.log("wsmove: %s: moving from %s, offline, to %s from its remote", w.Name, fromName, toName)
	cloned, left, err := m.cloneEach(w, dst, folders, origins, fromName, toName)
	if err != nil {
		return "", err
	}
	if !m.leave(w.ID) {
		if len(cloned) > 0 {
			_, _ = dst.Project("remove", map[string]any{"paths": cloned}, projectdir.PieceWait)
		}
		return "", m.cancelled(w.Name)
	}
	// Nothing on from is removed: its work not pushed is there, and goes to rescue branches when it is back.
	if err := m.commit(w.ID, to, nil, nil, fmt.Sprintf("%s moved to %s from its remote.", w.Name, toName)); err != nil {
		_, _ = dst.Project("remove", map[string]any{"paths": cloned}, projectdir.PieceWait)
		return "", err
	}
	var late string
	if m.Reclaim != nil {
		var urls []string
		for _, f := range folders {
			if origins[f] != "" {
				urls = append(urls, origins[f])
			}
		}
		pushed, done := m.pushedOn(urls, fromName)
		defer done()
		if err := m.Reclaim(from, fmt.Sprintf("%s moved to %s while it was offline", w.Name, toName), agents, pushed); err != nil {
			m.log("wsmove: %s: its sessions on %s not taken back: %v", w.Name, fromName, err)
			late = fmt.Sprintf(" Its agents' sessions on %s could not be taken back: %v", fromName, err)
		}
	}
	if s, ok := m.Sessions(); ok {
		for _, a := range agents {
			s.Forget(a)
		}
	}
	m.log("wsmove: %s: moved to %s from its remote", w.Name, toName)
	said = fmt.Sprintf("%s moved to %s from its remote: its agents' next sessions start there from their handoffs and their branches' last pushed commits. Work not pushed from %s stays there.",
		w.Name, toName, fromName)
	said += late
	if len(left) > 0 {
		said += fmt.Sprintf(" %s has no remote, so it stays on %s.", strings.Join(left, ", "), fromName)
	}
	return said, nil
}

// cloneEach clones each of w's folders that has a remote on dst, counting on the board and stopping at a cancel; what it cloned is removed
// again when it stops short. left is the folders with no remote, which stay behind.
func (m *Mover) cloneEach(w team.MovingWorkspace, dst projectdir.Remote, folders []string, origins map[string]string, fromName, toName string) (cloned, left []string, err error) {

	var toClone int64
	for _, f := range folders {
		if origins[f] != "" {
			toClone++
		}
	}
	if m.board().Cancelled(w.ID) {
		return nil, nil, m.cancelled(w.Name)
	}
	m.stage(w.ID, movestate.Clone)
	m.count(w.ID, 0, toClone)
	undo := func() {
		if len(cloned) > 0 {
			_, _ = dst.Project("remove", map[string]any{"paths": cloned}, projectdir.PieceWait)
		}
	}
	for _, f := range folders {
		url := origins[f]
		if url == "" {
			left = append(left, f)
			continue
		}
		if m.board().Cancelled(w.ID) {
			undo()
			return nil, nil, m.cancelled(w.Name)
		}
		if _, err := dst.Project("clone", map[string]any{"url": url, "path": f}, cloneWait); err != nil {
			if !projectdir.IsRefusal(err) {
				m.made(w.ID, []string{f}) // unanswered: it may have been made after all
			}
			undo()
			m.log("wsmove: %s: the clone of %s failed: %v", w.Name, f, err)
			return nil, nil, rpc.Refused(fmt.Sprintf("The clone on %s failed, so %s stays on %s: %v", toName, w.Name, fromName, err), "state", "")
		}
		cloned = append(cloned, f)
		m.made(w.ID, []string{f})
		m.count(w.ID, int64(len(cloned)), toClone)
	}
	return cloned, left, nil
}

// pushedOn is, for a task, what the remotes of the workspace's folders (urls, main folder first) hold of its recorded change now
// (gitrun.Pushed): a
// sentence for the comment of a session taken back from machine, read from the remotes at the move, as only what was pushed goes on
// elsewhere. Each remote is cloned once, at the first task that asks, without its files; done removes the clones.
func (m *Mover) pushedOn(urls []string, machine string) (pushed func(task int64) string, done func()) {
	clones := map[string]*clone{}
	done = func() {
		for _, c := range clones {
			if c.repo != "" {
				_ = os.RemoveAll(filepath.Dir(c.repo))
			}
		}
	}
	read := m.Pushed
	if read == nil {
		read = func(url string, task int64) (string, string, error) {
			c := clones[url]
			if c == nil {
				c = &clone{}
				c.repo, c.err = shallowClone(url)
				clones[url] = c
			}
			if c.err != nil {
				return "", "", c.err
			}
			recorded, err := db.RecordedCommits(m.DB, []int64{task})
			if err != nil {
				return "", "", err
			}
			return gitrun.Pushed(c.repo, recorded[task])
		}
	}
	return func(task int64) string {
		var failed error
		for _, url := range urls {
			branch, sha, err := read(url, task)
			if err != nil {
				failed = err
				continue
			}
			if branch != "" {
				return fmt.Sprintf("The last commit pushed is %s on %s; the work goes on from it.", sha[:min(len(sha), 9)], branch)
			}
		}
		if failed != nil {
			return fmt.Sprintf("What the remote holds of its work could not be read (%v); work not pushed from %s stays there.", failed, machine)
		}
		return fmt.Sprintf("None of its work was pushed from %s.", machine)
	}, done
}

// clone is a remote's clone made for pushedOn, or why it could not be made.
type clone struct {
	repo string
	err  error
}

// shallowClone clones url into a new temporary folder without its files' contents, asking no one for anything: the remote's branches
// and their commits, to read a task's from.
func shallowClone(url string) (string, error) {
	tmp, err := os.MkdirTemp("", "wsmove-pushed-")
	if err != nil {
		return "", err
	}
	repo := filepath.Join(tmp, "r")
	ctx, cancel := context.WithTimeout(context.Background(), cloneWait)
	defer cancel()
	if err := projectdir.RunGit(ctx, tmp, projectdir.NoPrompts(), "clone", "-q", "--no-checkout", "--filter=blob:none", "--", url, repo); err != nil {
		_ = os.RemoveAll(tmp)
		return "", err
	}
	return repo, nil
}
