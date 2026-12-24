package housekeeping

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

const (
	// WorktreeCleanEvery is how often the worktrees nobody needs are looked for, and TempIdle how long a temp's session must have been
	// closed before its folder goes.
	WorktreeCleanEvery = int64(3600)
	TempIdle           = int64(24 * 3600)
	// KeptShownAfter is how long a kept folder must have been idle before its reason is recorded for the desks list.
	KeptShownAfter = int64(7 * 24 * 3600)
)

// WorktreeClean removes, on this machine, the worktrees nobody needs that hold nothing worktreeprune.WhyKept would keep (uncommitted or
// untracked files, commits not landed, a lock, another agent working there): the folder and the row of one whose holder agent is gone,
// and only the folder of an idle temp's, which the pool makes again at the same path when the temp wakes; and the folder and the row of
// one nobody holds (an adopted side worktree) unused for TempIdle. A branch counts as landed also when the task board says so
// (worktreeprune.Landings). A pinned folder stays.
type WorktreeClean struct {
	Log     func(string)
	checked int64
}

// Check runs at most every WorktreeCleanEvery seconds.
func (c *WorktreeClean) Check(q db.Q, now int64) error {
	if c.checked != 0 && now-c.checked < WorktreeCleanEvery {
		return nil
	}
	c.checked = now
	spares, err := team.SpareWorktrees(q, now-TempIdle)
	if err != nil {
		return err
	}
	record, err := worktreeprune.LoadLandings(q)
	if err != nil {
		return err
	}
	kept := map[string]string{}
	for _, s := range spares {
		if gitrun.Elsewhere(s.Path) {
			continue
		}
		why, err := c.clean(q, s, record)
		if err != nil {
			return err
		}
		if why != "" && s.IdleSince < now-KeptShownAfter {
			kept[s.Path] = why
		}
	}
	return keepReasons(q, kept)
}

// keepReasons replaces the recorded reasons with kept: a folder gone or no longer kept loses its row.
func keepReasons(q db.Q, kept map[string]string) error {
	names, err := db.MetaNames(q, worktreeprune.KeptPrefix)
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := kept[strings.TrimPrefix(name, worktreeprune.KeptPrefix)]; !ok {
			if err := db.ClearMeta(q, name); err != nil {
				return err
			}
		}
	}
	for p, why := range kept {
		if err := db.SetMeta(q, worktreeprune.KeptPrefix+p, why); err != nil {
			return err
		}
	}
	return nil
}

// clean removes s's folder when nothing keeps it, and the row of a gone holder's. It returns why the folder stays, "" when it went.
func (c *WorktreeClean) clean(q db.Q, s team.SpareWorktree, record *worktreeprune.Landings) (string, error) {
	if _, err := os.Stat(s.Path); os.IsNotExist(err) {
		if !s.Gone {
			return "", nil
		}
		gitrun.Run(s.Repo, "worktree", "prune")
		return "", c.forget(q, s)
	}
	all := worktreeprune.List(s.Path)
	wt, ok := worktreeprune.Find(all, s.Path)
	if !ok || worktreeprune.Real(all[0].Path) == worktreeprune.Real(s.Path) {
		return "", nil
	}
	others, err := othersWorktrees(q, s.Holder)
	if err != nil {
		return "", err
	}
	why := worktreeprune.WhyKeptBy(wt, others, "", record)
	if why == worktreeprune.OnNoBranch {
		why = worktreeprune.DetachedWork(s.Path)
	}
	if why == worktreeprune.UncommittedWork && onlyScratch(s.Path) {
		return c.rescue(q, s)
	}
	if why != "" {
		return why, nil
	}
	if ok, why := worktreeprune.Remove(s.Path); !ok {
		c.Log(fmt.Sprintf("worktree clean: %s stays: %s", s.Path, why))
		return why, nil
	}
	if !s.Gone {
		c.Log(fmt.Sprintf("worktree clean: removed %s, its temp idle over a day", s.Path))
		return "", nil
	}
	return "", c.forget(q, s)
}

// rescue removes a landed folder that holds only untracked scratch, after its files go in one commit on a rescue branch.
func (c *WorktreeClean) rescue(q db.Q, s team.SpareWorktree) (string, error) {
	member := s.Holder
	if member == "" {
		member = "idle"
	}
	branch, err := worktreeprune.Rescue(s.Path, member, time.Now())
	if err != nil {
		c.Log(fmt.Sprintf("worktree clean: %s stays: %v", s.Path, err))
		return fmt.Sprintf("its files could not be saved: %v", err), nil
	}
	c.Log(fmt.Sprintf("worktree clean: removed %s, its untracked scratch kept on %s", s.Path, branch))
	if s.Gone || s.Holder == "" {
		return "", c.forget(q, s)
	}
	return "", nil
}

func (c *WorktreeClean) forget(q db.Q, s team.SpareWorktree) error {
	if err := worktreepool.Forget(q, s.Path); err != nil {
		return err
	}
	if s.Holder == "" {
		c.Log(fmt.Sprintf("worktree clean: removed %s, nobody holds it", s.Path))
		return nil
	}
	c.Log(fmt.Sprintf("worktree clean: removed %s, its agent is gone", s.Path))
	return nil
}

// othersWorktrees are the real paths of the worktrees every agent but holder records as the one it works in.
func othersWorktrees(q db.Q, holder string) (map[string]bool, error) {
	recorded, err := team.WorktreesBut(q, holder)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, wt := range recorded {
		if p := worktreepaths.RecordedPath(wt); p != "" {
			out[worktreeprune.Real(p)] = true
		}
	}
	return out, nil
}
