package landok

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// Held is how a task's OK stands for a change, as Holds read it.
type Held struct {
	// Holds is whether the OK holds for the change. Over a change other than the OK'd one, only its screen lines count: Rebased when
	// none differ from the OK'd change's; else Screen are the files that differ from Over's, Fix whether they are a fix (Fix), Lines how
	// many lines they change and Why, when they are no fix, what is not. A fix holds over the owner's own OK (Owner), which an automatic
	// OK is then written over; a later version is judged over the owner's OK again, the automatic ones skipped, so the fixes since his
	// look add up and are bounded together. Over an automatic OK with no OK of the owner's under it a fix holds not.
	Holds, Rebased bool
	Screen         []gitrun.ChangedFile
	Fix            bool
	Lines          int
	Why            string
	ReadError      bool
	// OK is whether the task's newest verdict is an OK, Auto whether that OK was automatic; Judged and Tip are the change it was given
	// for, which a later read compares to tell whether the verdict moved since.
	OK, Auto    bool
	Judged, Tip string
	// Old is the OK'd change as the repo reads it now, nil when there is no OK or its change cannot be read.
	Old *gitrun.Change
	// Over is the OK'd change Screen was read over: the owner's newest own OK when Old is an automatic OK over it, else Old; Owner whether
	// it is the owner's own OK.
	Over  *gitrun.Change
	Owner bool
}

// FixLines is how many lines a change may change and still be a fix to a screen: more is a change worth the founder's look.
const FixLines = 150

// Holds is whether the OK of task tid holds for ch, read from repo: the task's newest verdict is an OK (the founder's or an automatic
// one, with no Send back after it), and ch is the change it was given for, or differs from it in no screen line or, over the owner's
// own newest OK, in its screen lines only by a fix (over).
// An empty ch, nothing of the task left to land or no repo to read it in, is covered by any OK. It writes nothing.
func Holds(q db.Q, repo string, tid int64, ch gitrun.Change) (Held, error) {
	main := ""
	if repo != "" {
		main = gitrun.BaseOf(repo).FullRef()
	}
	return holdsOn(q, repo, main, tid, ch)
}

// holdsOn is Holds with the OK'd change read less the task's commits main, a commit or ref of the default branch, holds under a new sha
// (okdChange): the default branch at a handoff, and the base of the commits a push check judges, which the push itself does not hold.
func holdsOn(q db.Q, repo, main string, tid int64, ch gitrun.Change) (Held, error) {
	r, err := db.TaskReview(q, tid)
	if err != nil || r == nil || !r.OK {
		return Held{}, err
	}
	h := Held{OK: true, Auto: r.Auto, Judged: r.Judged, Tip: r.JudgedTip}
	if repo != "" && r.JudgedTip != "" {
		if old, err := okdChange(q, repo, tid, r.JudgedTip, main); err == nil && old.ID != "" {
			h.Old = &old
		}
	}
	switch {
	case ch.ID == "" || ch.ID == r.Judged:
		h.Holds = true
	case h.Old != nil:
		owner := ""
		if r.Auto {
			owner = r.OwnerTip
		}
		h.over(q, repo, main, tid, ch, owner)
	}
	return h, nil
}

// okdChange is the change of task tid's that an OK given at tip was for, as repo reads it now: tip's commits off the default branch as
// a finish reads them (gitrun.ChangeOfOwn), less those another task's change records (work the task's was stacked on) and those main
// (a commit or ref of the default branch; "" keeps them) holds under a new sha (a rebase landed them), so work that landed before is not
// read as the task's. The zero Change when none is left.
func okdChange(q db.Q, repo string, tid int64, tip, main string) (gitrun.Change, error) {
	all, err := gitrun.Unlanded(repo, tip)
	if err != nil {
		return gitrun.Change{}, err
	}
	landed := map[string]bool{}
	if main != "" {
		found, err := gitrun.Find(repo, all, main)
		if err != nil {
			return gitrun.Change{}, err
		}
		for _, f := range found {
			for _, i := range f.Of {
				landed[all[i].SHA] = true
			}
		}
	}
	c, _, err := gitrun.ChangeOfOwn(repo, tip, "", all, func(c gitrun.AuthoredCommit) bool {
		if landed[c.SHA] {
			return false
		}
		others, err := db.OthersCommit(q, tid, c)
		return err != nil || !others
	})
	return c, err
}

// over judges ch over the OK'd change, h.Old, by its screen lines alone: tests, tools, generated and every other non-screen file never
// ask again. It holds as rebased when no screen line differs (a clean rebase, gitrun.Change.KeptFrom, is read first). Else, when Old is
// an automatic OK over the owner's own OK at commit owner, the screen lines are read again over that change; it holds as a fix when the
// screen lines that differ are edits of existing screen files within FixLines (Fix) and are read over the owner's OK, and asks again
// otherwise. An owner's change that cannot be read leaves the read over Old.
func (h *Held) over(q db.Q, repo, main string, tid int64, ch gitrun.Change, owner string) {
	if ch.KeptFrom(repo, *h.Old) {
		h.Holds, h.Rebased = true, true
		return
	}
	ui := db.UIPackagesAt(repo, ch.Tip)
	h.Over, h.Owner = h.Old, !h.Auto
	screen, err := screenSince(repo, ch, *h.Old, ui)
	if err == nil && len(screen) > 0 && owner != "" {
		if c, cerr := okdChange(q, repo, tid, owner, main); cerr == nil && c.ID != "" {
			h.Over, h.Owner = &c, true
			screen, err = screenSince(repo, ch, c, ui)
		}
	}
	if err != nil {
		h.ReadError = true
		h.Why = "its screen lines since the OK could not be read: " + err.Error()
		return
	}
	if len(screen) == 0 {
		h.Holds, h.Rebased = true, true
		return
	}
	h.Screen = screen
	h.Fix, h.Lines, h.Why = Fix(screen, ui)
	h.Holds = h.Fix && h.Owner
}

// screenSince is the files of ch.Since(old) that are screen work and read otherwise at ch's tip than at old's: no test file, none
// main's attributes at ch's base mark linguist-generated (never the change's own attributes), and none whose content is as OK'd, as
// when part of the OK'd change landed on main by another commit.
func screenSince(repo string, ch, old gitrun.Change, ui db.UIPackages) ([]gitrun.ChangedFile, error) {
	var screen []gitrun.ChangedFile
	for _, f := range ch.Since(old) {
		if db.IsScreen(f.Path, ui) && !db.TestPath(f.Path) {
			screen = append(screen, f)
		}
	}
	if len(screen) == 0 {
		return nil, nil
	}
	generated, err := generatedAt(repo, ch.Base, screen)
	if err != nil {
		return nil, err
	}
	same := sameAt(repo, old.Tip, ch.Tip, screen)
	out := screen[:0]
	for _, f := range screen {
		if !generated[f.Path] && !same[f.Path] {
			out = append(out, f)
		}
	}
	return out, nil
}

// sameAt is which of files hold the same blob at commits a and b. A path git cannot read at both is not the same, and when any cannot
// be read none is: what is unread is judged.
func sameAt(repo, a, b string, files []gitrun.ChangedFile) map[string]bool {
	args := []string{"--no-optional-locks", "rev-parse"}
	for _, f := range files {
		args = append(args, a+":"+f.Path, b+":"+f.Path)
	}
	r := gitrun.RunTimeout(repo, 20*time.Second, args...)
	blobs := strings.Fields(r.Stdout)
	out := map[string]bool{}
	if r.RC != 0 || len(blobs) != 2*len(files) {
		return out
	}
	for i, f := range files {
		out[f.Path] = blobs[2*i] == blobs[2*i+1]
	}
	return out
}

// generatedAt is which of files the attributes repo holds at rev mark linguist-generated, a person's global attributes file left out.
func generatedAt(repo, rev string, files []gitrun.ChangedFile) (map[string]bool, error) {
	args := []string{"--no-optional-locks", "-c", "core.attributesFile=/dev/null", "check-attr", "-z", "--source", rev, "linguist-generated", "--"}
	for _, f := range files {
		args = append(args, f.Path)
	}
	r := gitrun.RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git check-attr in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	out := map[string]bool{}
	parts := strings.Split(r.Stdout, "\x00")
	for i := 0; i+2 < len(parts); i += 3 {
		if parts[i+2] == "set" || parts[i+2] == "true" {
			out[parts[i]] = true
		}
	}
	return out, nil
}

// Fix is whether files are a fix to a screen: each an edit of an existing non-test text file of the screen work, at most FixLines lines
// in all; why names what is not.
func Fix(files []gitrun.ChangedFile, ui db.UIPackages) (fix bool, lines int, why string) {
	for _, f := range files {
		switch {
		case f.Status == 'A':
			return false, 0, "a new file, " + f.Path
		case f.Status == 'D':
			return false, 0, "a deleted file, " + f.Path
		case !db.IsScreen(f.Path, ui):
			return false, 0, "a file outside the screens, " + f.Path
		case db.TestPath(f.Path):
			return false, 0, "a test file, " + f.Path
		case f.Binary:
			return false, 0, "a binary file, " + f.Path
		case f.Lines() == 0:
			return false, 0, "a mode change, " + f.Path
		}
		lines += f.Lines()
	}
	if lines > FixLines {
		return false, lines, fmt.Sprintf("%d lines, over the %d of a fix", lines, FixLines)
	}
	return true, lines, ""
}

// Same is whether the newest verdict as r reads it is still the one h was read with.
func (h Held) Same(r *db.Review) bool {
	if r == nil {
		return !h.OK
	}
	return r.OK == h.OK && (!h.OK || r.Auto == h.Auto && r.Judged == h.Judged && r.JudgedTip == h.Tip)
}
