// Package landok is the push-level side of the screen gate: what a push to the default branch lands is matched to the OKs the founder
// (or the automatic OK of a fix) gave, by the content id each OK was given for (gitrun.Change.ID), never by commit text. A stretch of
// commits with screen work that no OK holds for is refused before the push (land.check, run by the land guard as the workspace's
// land_check) and reported after it (the watcher in package gates).
package landok

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// Command is what a workspace's land_check holds to run this check before a push; the watcher looks only at workspaces whose land_check
// holds it.
const Command = "hl land check"

// MaxCommits is the most commits a change OK'd for its content alone is looked for in; one a task's OK holds for may be any length.
const MaxCommits = 20

// Unapproved is a stretch of commits that lands screen work no OK holds for.
type Unapproved struct {
	From, To gitrun.Commit // its first and last commit
	Content  string        // its change's id
	Tasks    []int64       // the tasks it belongs to: by the Ready made at its last commit, else by the changes recorded for them
	Part     *Part         // set when the push lands only some commits of an OK'd change of one of Tasks
}

// Part is a push that lands Carried of the Of commits of Task's OK'd change, Base..Tip, matched by patch.
type Part struct {
	Task        int64
	Carried, Of int
	Base, Tip   string
}

// Line is the refusal or notice line for u.
func (u Unapproved) Line() string {
	at := short(u.To.SHA)
	if u.From.SHA != u.To.SHA {
		at = short(u.From.SHA) + ".." + at
	}
	if p := u.Part; p != nil {
		return fmt.Sprintf("T%d (%s, content %s) lands %d of the %d commits its OK was given for: land the branch whole, %s..%s", p.Task, at,
			short(u.Content), p.Carried, p.Of, short(p.Base), short(p.Tip))
	}
	who := "no task's recorded change holds it"
	if len(u.Tasks) > 0 {
		ts := make([]string, len(u.Tasks))
		for i, t := range u.Tasks {
			ts[i] = fmt.Sprintf("T%d", t)
		}
		who = strings.Join(ts, ", ")
	}
	return fmt.Sprintf("%s (%s, content %s) lands screen work no OK was given for", who, at, short(u.Content))
}

// Find is each stretch of base..tip in repo that lands screen work no OK holds for. The commits are matched from the oldest: the longest
// stretch from there whose change has an OK, or that the OK of the task its last commit is of holds for (Holds, as the handoff gate
// reads it), passes as one; else the commit alone passes when it has no screen work, and is Unapproved
// when it has. The commits are those on tip's first-parent line: a merge is one step, the change it brings over its first parent.
func Find(q db.Q, repo, base, tip string) ([]Unapproved, error) {
	commits, err := gitrun.Commits(repo, base, tip, false)
	if err != nil || len(commits) == 0 {
		return nil, err
	}
	if all, err := gitrun.ChangeBetween(repo, base, tip); err != nil || !Screen(all, db.UIPackagesAt(repo, all.Tip)) {
		return nil, err
	}
	of, err := db.TasksByAuthor(q, keys(commits))
	if err != nil {
		return nil, err
	}
	m := matcher{q: q, repo: repo, points: append([]string{base}, shas(commits)...), commits: commits, of: of, oked: map[int64]*gitrun.Change{}}
	var out []Unapproved
	for i := 0; i < len(commits); {
		j, err := m.longestOK(i)
		if err != nil {
			return nil, err
		}
		if j > i {
			i = j
			continue
		}
		u, err := judge(q, repo, m.points[i], commits[i:i+1])
		if err != nil {
			return nil, err
		}
		if u != nil {
			u.Part = m.part(*u, m.points[i])
			out = append(out, *u)
		}
		i++
	}
	return out, nil
}

// matcher matches a push's commits to OKs; points are its base and then each commit's sha.
type matcher struct {
	q       db.Q
	repo    string
	points  []string
	commits []gitrun.Commit
	of      map[gitrun.AuthorKey][]int64 // the tasks whose recorded change holds a commit, by its author key
	oked    map[int64]*gitrun.Change     // a task's newest OK'd change, nil when it has none or it cannot be read
}

// longestOK is the end of the longest stretch from commit i whose change an OK holds for; i when none does. A task the commits from i
// are of is asked first, as the handoff gate asks it (Holds), at any length; else an OK given for the change's content, in at most
// MaxCommits commits.
func (m matcher) longestOK(i int) (int, error) {
	if j, err := m.heldByTask(i); err != nil || j > i {
		return j, err
	}
	for j := min(len(m.points)-1, i+MaxCommits); j > i; j-- {
		ch, err := gitrun.ChangeBetween(m.repo, m.points[i], m.points[j])
		if err != nil {
			return 0, err
		}
		if tid, err := db.OKFor(m.q, ch.ID); err != nil || tid != 0 {
			return j, err
		}
	}
	return i, nil
}

// heldByTask is the end of the longest stretch from commit i that the OK of the task its last commit is of holds for with no screen line
// changed (Holds); i when
// none does. A commit is of the tasks whose recorded change holds it; one no recorded change holds is of the tasks of the nearest one
// before it. Past MaxCommits only all of a task's commits
// are asked for, as the handoff gate reads them, so a long push costs no more reads for each commit than a short one.
func (m matcher) heldByTask(i int) (int, error) {
	of := make([][]int64, len(m.commits))
	for n := i; n < len(m.commits); n++ {
		if of[n] = m.of[m.commits[n].Key]; len(of[n]) == 0 && n > i {
			of[n] = of[n-1]
		}
	}
	oked, whole := map[int64]bool{}, map[int64]bool{}
	for j := len(m.commits); j > i; j-- {
		for _, tid := range of[j-1] {
			if _, seen := oked[tid]; !seen {
				h, err := Holds(m.q, "", tid, gitrun.Change{})
				if err != nil {
					return 0, err
				}
				oked[tid] = h.OK
			}
			if !oked[tid] || whole[tid] && j-i > MaxCommits {
				continue
			}
			whole[tid] = true
			ch, err := gitrun.ChangeBetween(m.repo, m.points[i], m.points[j])
			if err != nil {
				return 0, err
			}
			// A fix over the OK passes only by the automatic OK the handoff wrote for it: a commit of an OK'd task must not carry
			// screen lines of other work.
			if h, err := Holds(m.q, m.repo, tid, ch); err != nil || h.Holds && h.Lines == 0 {
				return j, err
			}
		}
	}
	return i, nil
}

// part is the first of u's tasks whose OK'd change u lands some commits of, by sha or by patch, while others are not in the push; nil
// when none is, or when that cannot be read, since it only words the refusal.
func (m matcher) part(u Unapproved, base string) *Part {
	push := m.points[len(m.points)-1]
	for _, tid := range u.Tasks {
		old, err := m.okedChange(tid)
		if err != nil || old == nil {
			continue
		}
		all, ok1 := cherry(m.repo, old.Base, old.Tip, old.Base)
		left, ok2 := cherry(m.repo, push, old.Tip, old.Base)
		if !ok1 || !ok2 || left.out == 0 || left.out >= all.out {
			continue
		}
		if mine, ok := cherry(m.repo, old.Tip, u.To.SHA, base); !ok || mine.in == 0 && !ancestor(m.repo, u.To.SHA, old.Tip) {
			continue
		}
		return &Part{Task: tid, Carried: all.out - left.out, Of: all.out, Base: old.Base, Tip: old.Tip}
	}
	return nil
}

func ancestor(repo, a, b string) bool {
	return gitrun.Run(repo, "merge-base", "--is-ancestor", a, b).RC == 0
}

// picks counts the commits of a range whose patch an upstream holds (in) and those it does not (out).
type picks struct{ in, out int }

// cherry is git cherry upstream head limit: how many of limit..head's commits upstream holds by patch; false when git fails.
func cherry(repo, upstream, head, limit string) (picks, bool) {
	r := gitrun.RunTimeout(repo, 20*time.Second, "--no-optional-locks", "cherry", upstream, head, limit)
	if r.RC != 0 {
		return picks{}, false
	}
	var p picks
	for _, l := range strings.Split(r.Stdout, "\n") {
		switch {
		case strings.HasPrefix(l, "- "):
			p.in++
		case strings.HasPrefix(l, "+ "):
			p.out++
		}
	}
	return p, true
}

// okedChange is task tid's newest OK'd change as repo reads it now, nil when its newest verdict is no OK or that change cannot be read.
func (m matcher) okedChange(tid int64) (*gitrun.Change, error) {
	if old, seen := m.oked[tid]; seen {
		return old, nil
	}
	m.oked[tid] = nil
	r, err := db.TaskReview(m.q, tid)
	if err != nil || r == nil || !r.OK || r.JudgedTip == "" {
		return nil, err
	}
	if old, err := gitrun.ChangeAt(m.repo, r.JudgedTip); err == nil && old.ID != "" {
		m.oked[tid] = &old
	}
	return m.oked[tid], nil
}

// judge is commits (from base) as one Unapproved when their change has screen work and no OK holds for it; nil otherwise.
func judge(q db.Q, repo, base string, commits []gitrun.Commit) (*Unapproved, error) {
	last := commits[len(commits)-1]
	ch, err := gitrun.ChangeBetween(repo, base, last.SHA)
	if err != nil || ch.ID == "" || !Screen(ch, db.UIPackagesAt(repo, ch.Tip)) {
		return nil, err
	}
	if tid, err := db.OKFor(q, ch.ID); err != nil || tid != 0 {
		return nil, err
	}
	tasks, err := db.ReadyAt(q, last.SHA)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 && len(commits) == 1 && last.Merge {
		if commits, err = gitrun.Commits(repo, base, last.SHA, true); err != nil {
			return nil, err
		}
	}
	if len(tasks) == 0 {
		of, err := db.TasksByAuthor(q, keys(commits))
		if err != nil {
			return nil, err
		}
		for _, c := range commits {
			for _, t := range of[c.Key] {
				if !slices.Contains(tasks, t) {
					tasks = append(tasks, t)
				}
			}
		}
	}
	return &Unapproved{From: commits[0], To: last, Content: ch.ID, Tasks: tasks}, nil
}

// Screen is whether ch has screen work (db.IsScreen), as the screen gate reads a finish's change; a change of only deletions has none. ui
// reads the packages at its tip (db.UIPackagesAt).
func Screen(ch gitrun.Change, ui db.UIPackages) bool {
	screen, kept := false, false
	for _, f := range ch.Files {
		screen = screen || db.IsScreen(f.Path, ui)
		kept = kept || f.Status != 'D'
	}
	return screen && kept
}

func shas(cs []gitrun.Commit) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.SHA
	}
	return out
}

func keys(cs []gitrun.Commit) []gitrun.AuthorKey {
	out := make([]gitrun.AuthorKey, len(cs))
	for i, c := range cs {
		out[i] = c.Key
	}
	return out
}

func short(sha string) string { return sha[:min(len(sha), 12)] }
