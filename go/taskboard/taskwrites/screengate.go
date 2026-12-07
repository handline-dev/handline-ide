package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/landok"
)

// The screen gate: a finish handed to the land_by agent whose change has screen work waits for an OK, whoever asked for it. The daemon
// reads the change from the repo itself; a fix to a screen with a fresh-eyes record takes an automatic OK, anything else is Ready for the
// founder. An OK holds only for the change it was given for, and a later change is judged over the one OK'd.

// screenRead is a finish's change as read before its handoff, with how it stands as a fix.
type screenRead struct {
	change gitrun.Change
	screen bool
	// fix is whether the change (over the OK'd one, okTip, when there is one) only edits existing non-test screen files, in at most limit
	// lines; why says what is not, else "".
	fix   bool
	lines int
	limit int64
	why   string
	okTip string
	// kept: the change is the OK'd one rebased, cleanly or with its own lines as they were but for main's (gitrun.Change.KeptFrom), so that OK, whoever gave it, holds
	kept   bool
	unread bool // the change could not be read: due, and no fix
	// unnamed: no commit names the task, yet the agent's own worktree holds screen work not landed, which no OK could be bound to
	unnamed bool
	read    bool     // the agent's repo was read for the change: the land_by agent is told what was found
	commits []string // the change's commits, which a sha the note names is checked against; nil when they could not be listed
	picks   int      // how many of commits are not merges: what a lander picks
}

// goesToLandBy is whether a handoff of task tid to `to` reaches the task's land_by agent, a seat of it included (paths.TakesTask).
func goesToLandBy(q db.Q, tid int64, to string) bool {
	landBy, err := landByOf(q, tid)
	if err != nil || landBy == "" {
		return false
	}
	dest, err := paths.TakesTask(q, to, tid)
	return err == nil && dest == landBy
}

// landByOf is the land_by agent of the workspace task tid's owner is in, "" for none.
func landByOf(q db.Q, tid int64) (string, error) {
	return ruleOf(q, tid, team.RuleLandBy)
}

// ruleOf is the kept rule key of the workspace task tid's owner is in, "" for none.
func ruleOf(q db.Q, tid int64, key string) (string, error) {
	rules, err := rulesOf(q, tid)
	for _, r := range rules {
		if r.Key == key {
			s, _ := r.Value.(string)
			return s, err
		}
	}
	return "", err
}

// rulesOf is the kept rules of the workspace task tid's owner is in.
func rulesOf(q db.Q, tid int64) ([]team.KeptRule, error) {
	var owner string
	if err := q.QueryRow("SELECT owner FROM tasks WHERE id = ?", tid).Scan(&owner); err != nil {
		if err == sql.ErrNoRows {
			err = nil
		}
		return nil, err
	}
	rules, _, err := team.AgentRules(q, owner)
	return rules, err
}

// unnamedScreenWork is whether agent's own worktree has screen work not landed while no commit names task tid, in a workspace whose
// land_check is landok.Command: the land check would refuse that push, and no Ready can carry an OK for it. A worktree of another repo
// than repo is not read. What cannot be read passes: the land check still refuses the push.
func unnamedScreenWork(q db.Q, repo, agent string, tid int64) bool {
	if rules, err := rulesOf(q, tid); err != nil || !landok.Gated(rules) {
		return false
	}
	var recorded sql.NullString
	if err := q.QueryRow("SELECT worktree FROM agent_state WHERE agent = ?", agent).Scan(&recorded); err != nil {
		return false
	}
	wt := handoff.WorktreePath(recorded.String)
	if wt == "" || commonDir(wt) != commonDir(repo) {
		return false
	}
	own, err := gitrun.ChangeAt(wt, "HEAD")
	return err == nil && own.ID != "" && landok.Screen(own, db.UIPackagesAt(wt, own.Tip))
}

func commonDir(dir string) string {
	return strings.TrimSpace(gitrun.Run(dir, "rev-parse", "--path-format=absolute", "--git-common-dir").Stdout)
}

// readScreen reads task tid's change from agent's repo when `to` is the task's land_by agent; the zero screenRead otherwise, or when
// there is no change (which no OK is then bound to). A change that cannot be read is held as screen work that is no fix: the gate
// fails closed.
func readScreen(q db.Q, home, agent string, tid int64, to string) screenRead {
	if !goesToLandBy(q, tid, to) {
		return screenRead{}
	}
	cfg, err := team.NewRoster(home).Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		return screenRead{}
	}
	ch, err := gitrun.TaskChange(repo, tid)
	if err != nil {
		return screenRead{screen: true, unread: true, read: true, why: "its change could not be read: " + err.Error()}
	}
	if ch.ID == "" {
		return screenRead{change: gitrun.Change{Branch: ch.Branch, Tip: ch.Tip}, unnamed: unnamedScreenWork(q, repo, agent, tid), read: true}
	}
	ui := db.UIPackagesAt(repo, ch.Tip)
	s := screenRead{change: ch, screen: landok.Screen(ch, ui), limit: team.ScreenFixLinesOf(home, cfg), read: true}
	if cs, err := gitrun.Commits(repo, ch.Base, ch.Tip, true); err == nil {
		for _, c := range cs {
			s.commits = append(s.commits, c.SHA)
			if !c.Merge {
				s.picks++
			}
		}
	}
	judged := ch.Files
	if r, err := db.TaskReview(q, tid); err == nil && r != nil && r.OK && r.JudgedTip != "" && r.Judged != ch.ID {
		if old, err := gitrun.ChangeAt(repo, r.JudgedTip); err == nil {
			judged, s.okTip, s.kept = ch.Since(old), r.JudgedTip, ch.KeptFrom(repo, old)
		}
	}
	if s.screen {
		s.fix, s.lines, s.why = screenFix(judged, ui, s.limit)
	}
	return s
}

// screenFix is whether files are a fix to a screen: each an edit of an existing non-test text file of the screen work, at most limit
// lines in all; why names what is not.
func screenFix(files []gitrun.ChangedFile, ui db.UIPackages, limit int64) (fix bool, lines int, why string) {
	for _, f := range files {
		switch {
		case f.Status == 'A':
			return false, 0, "a new file, " + f.Path
		case f.Status == 'D':
			return false, 0, "a deleted file, " + f.Path
		case db.WorkOf(f.Path, ui) != db.WorkScreen:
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
	if int64(lines) > limit {
		return false, lines, fmt.Sprintf("%d lines, over screen_fix_lines %d", lines, limit)
	}
	return true, lines, ""
}

// screenAuto is whether a screen finish goes on with an automatic OK, and why not when it does not: the OK'd change rebased, or a fix with
// a fresh-eyes record; never after a Redo the founder has not OK'd since.
func screenAuto(tx *sql.Tx, tid int64, s screenRead, freshEyes string, files []attachments.Info) (bool, string, error) {
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return false, "", err
	}
	switch {
	case r != nil && !r.OK && r.Redo > 0:
		return false, "sent back by the founder", nil
	case s.okTip != "" && (r == nil || !r.OK || r.JudgedTip != s.okTip):
		return false, "its OK changed while it was read", nil
	case s.kept:
		return true, "", nil
	case !s.fix:
		return false, "not a fix: " + s.why, nil
	case !hasRecord(freshEyes, files):
		return false, "no fresh-eyes record: the before and after pictures in files and the fresh-eyes answer in fresh_eyes", nil
	}
	return true, "", nil
}

// keptOK is whether s is the OK'd change rebased, its OK still the task's newest verdict as tx reads it.
func keptOK(tx *sql.Tx, tid int64, s screenRead) (bool, error) {
	if !s.kept {
		return false, nil
	}
	r, err := db.TaskReview(tx, tid)
	return err == nil && r != nil && r.OK && r.JudgedTip == s.okTip, err
}

// hasRecord is whether a finish carries a fresh-eyes record: the answer, and at least two pictures (before and after).
func hasRecord(freshEyes string, files []attachments.Info) bool {
	pictures := 0
	for _, f := range files {
		if strings.HasPrefix(f.Mime, "image/") {
			pictures++
		}
	}
	return strings.TrimSpace(freshEyes) != "" && pictures >= 2
}

// changeFields are what a Ready or a verdict keeps of the change it is for; none when no change was read.
func changeFields(content, tip string) []db.KV {
	if content == "" {
		return nil
	}
	return []db.KV{{K: "content", V: content}, {K: "tip", V: tip}}
}

// screenFields are what a screen finish's Ready keeps: the record it came with, the founder's words of its request, and how it stood as a
// fix.
func screenFields(tx *sql.Tx, tid int64, s screenRead, freshEyes string) ([]db.KV, error) {
	words, err := db.RequestWords(tx, tid)
	if err != nil {
		return nil, err
	}
	out := []db.KV{{K: "screen", V: true}, {K: "fix", V: s.fix}, {K: "lines", V: s.lines}}
	for _, f := range [][2]string{{"not_fix", s.why}, {"fresh_eyes", strings.TrimSpace(freshEyes)}, {"request", words}, {"over", s.okTip}} {
		if f[1] != "" {
			out = append(out, db.KV{K: f[0], V: f[1]})
		}
	}
	return out, nil
}

// shortID is a content id as a line names it.
func shortID(id string) string {
	return id[:min(len(id), 12)]
}

// autoWhy is the line an automatic OK is told by, with the commit it was given for.
func autoWhy(s screenRead) string {
	if s.kept {
		return fmt.Sprintf("the approved change rebased, none of its own lines changed since %s; content %s at %s", shortID(s.okTip),
			shortID(s.change.ID), shortID(s.change.Tip))
	}
	return fmt.Sprintf("a fix to a screen, %d lines of at most %d; content %s at %s", s.lines, s.limit, shortID(s.change.ID), shortID(s.change.Tip))
}

// okNote is how the founder's OK of a Ready opens its note to the land_by agent: with the commit he saw, when a change was read.
func okNote(r *db.Review, evidence int64) string {
	who := "the founder"
	if evidence != 0 {
		who = fmt.Sprintf("the founder's comment %d", evidence)
	}
	if r.Tip == "" {
		return fmt.Sprintf("Approved (%s). ", who)
	}
	return fmt.Sprintf("Approved (%s), at %s. ", who, shortID(r.Tip))
}

// okHeld is the line a finish handed to its land_by agent is told by when an OK already holds for its change, so no Ready comes; "" when
// none does.
func okHeld(q db.Q, tid int64, s screenRead) (string, error) {
	if s.change.ID == "" {
		return "", nil
	}
	r, err := db.TaskReview(q, tid)
	if err != nil || r == nil || !r.OK || r.Judged != s.change.ID {
		return "", err
	}
	landBy, err := landByOf(q, tid)
	if err != nil || landBy == "" {
		return "", err
	}
	who := "the founder's OK"
	if r.Auto {
		who = "an automatic OK"
	}
	return fmt.Sprintf("T%d's change already has %s (content %s at %s): it goes to %s as is", tid, who, shortID(r.Judged),
		shortID(r.JudgedTip), addr.Ref(landBy)), nil
}
