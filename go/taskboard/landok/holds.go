package landok

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// Held is how a task's OK stands for a change, as Holds read it.
type Held struct {
	// Holds is whether the OK holds for the change; Rebased whether it holds because the change is the OK'd one rebased, and Why, when
	// its own lines changed in that rebase, the kinds of adapting to main that kept it (Kept).
	Holds, Rebased bool
	Why            string
	// OK is whether the task's newest verdict is an OK, Auto whether that OK was automatic; Judged and Tip are the change it was given
	// for, which a later read compares to tell whether the verdict moved since.
	OK, Auto    bool
	Judged, Tip string
	// Old is the OK'd change as the repo reads it now, nil when there is no OK or its change cannot be read.
	Old *gitrun.Change
}

// Holds is whether the OK of task tid holds for ch, read from repo: the task's newest verdict is an OK (the founder's or an automatic
// one, with no Send back after it), and ch is the change it was given for or that change kept through a rebase (Kept). An empty ch,
// nothing of the task left to land or no repo to read it in, is covered by any OK. It writes nothing.
func Holds(q db.Q, repo string, tid int64, ch gitrun.Change) (Held, error) {
	r, err := db.TaskReview(q, tid)
	if err != nil || r == nil || !r.OK {
		return Held{}, err
	}
	h := Held{OK: true, Auto: r.Auto, Judged: r.Judged, Tip: r.JudgedTip}
	if repo != "" && r.JudgedTip != "" {
		if old, err := gitrun.ChangeAt(repo, r.JudgedTip); err == nil && old.ID != "" {
			h.Old = &old
		}
	}
	switch {
	case ch.ID == "" || ch.ID == r.Judged:
		h.Holds = true
	case h.Old != nil:
		h.Why, h.Rebased = Kept(repo, *h.Old, ch)
		h.Holds = h.Rebased
	}
	return h, nil
}

// Kept is whether ch is old, an OK'd change, kept through a rebase: cleanly, or with its own lines as they were but for main's
// (gitrun.Change.KeptFrom), or with its own lines changed only to fit main (adapted), which why names.
func Kept(repo string, old, ch gitrun.Change) (why string, kept bool) {
	if ch.ID == "" {
		return "", false
	}
	if ch.KeptFrom(repo, old) {
		return "", true
	}
	return adapted(repo, old, ch)
}

// Same is whether the newest verdict as r reads it is still the one h was read with.
func (h Held) Same(r *db.Review) bool {
	if r == nil {
		return !h.OK
	}
	return r.OK == h.OK && (!h.OK || r.Auto == h.Auto && r.Judged == h.Judged && r.JudgedTip == h.Tip)
}
