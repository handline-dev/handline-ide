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
	repo   string // the folder of the agent's workspace the change was read in: its own, else the first other one that holds it
	change gitrun.Change
	screen bool
	// fix is whether the change (over the OK'd one, okTip, when there is one) only edits existing non-test screen files, in at most
	// screenFixLines lines; why says what is not, else "".
	fix   bool
	lines int
	why   string
	okTip string
	// held is how the task's OK stands for the change (landok.Holds), read with it before the write
	held   landok.Held
	unread bool // the change could not be read: due, and no fix
	// unnamed: no commit names the task, yet the agent's own worktree holds screen work not landed, which no OK could be bound to
	unnamed bool
	landed  string   // where work that landed is, for what unnamed refuses: origin's copy of the default branch, else the local one
	read    bool     // the agent's repo was read for the change: the land_by agent is told what was found
	commits []string // the change's commits, which a sha the note names is checked against; nil when they could not be listed
	picks   int      // how many of commits are not merges: what a lander picks
	// unknown says why a fix may not take an automatic OK: the folders new to the agent, or that its record
	// could not be read; "" when every folder is known.
	unknown string
}

// screenFixLines is how many lines a change may change and still be a fix to a screen: more is a change worth the founder's look.
const screenFixLines = 150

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
	r := team.NewRoster(home)
	cfg, err := r.Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		held, _ := landok.Holds(q, "", tid, gitrun.Change{}) // no change to read: an OK covers it
		return screenRead{held: held}
	}
	repo, ch, err := taskChangeIn(append([]string{repo}, r.OtherFolders(agent)...), tid)
	if err != nil {
		return screenRead{repo: repo, screen: true, unread: true, read: true, why: "its change could not be read: " + err.Error()}
	}
	held, _ := landok.Holds(q, repo, tid, ch) // what cannot be read holds nothing
	if ch.ID == "" {
		return screenRead{repo: repo, change: gitrun.Change{Branch: ch.Branch, Tip: ch.Tip}, unnamed: unnamedScreenWork(q, repo, agent, tid), landed: gitrun.BaseOf(repo).Ref(), read: true, held: held}
	}
	ui := db.UIPackagesAt(repo, ch.Tip)
	s := screenRead{repo: repo, change: ch, screen: landok.Screen(ch, ui), read: true, held: held}
	if cs, err := gitrun.Commits(repo, ch.Base, ch.Tip, true); err == nil {
		for _, c := range cs {
			s.commits = append(s.commits, c.SHA)
			if !c.Merge {
				s.picks++
			}
		}
	}
	judged := ch.Files
	if held.Old != nil && held.Judged != ch.ID {
		judged, s.okTip = ch.Since(*held.Old), held.Tip
	}
	if s.screen {
		s.fix, s.lines, s.why = screenFix(judged, ui)
	}
	if s.fix {
		okd := held.Old
		if held.Auto {
			okd = nil
		}
		s.unknown = unknownFolders(q, repo, agent, tid, judged, okd)
	}
	return s
}

// screenFix is whether files are a fix to a screen: each an edit of an existing non-test text file of the screen work, at most
// screenFixLines lines in all; why names what is not.
func screenFix(files []gitrun.ChangedFile, ui db.UIPackages) (fix bool, lines int, why string) {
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
	if lines > screenFixLines {
		return false, lines, fmt.Sprintf("%d lines, over the %d of a fix", lines, screenFixLines)
	}
	return true, lines, ""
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

// autoWhy is the line the automatic OK of a screen fix is told by, with the commit it was given for.
func autoWhy(s screenRead) string {
	return fmt.Sprintf("a fix to a screen, %d lines of at most %d; content %s at %s", s.lines, screenFixLines, shortID(s.change.ID), shortID(s.change.Tip))
}

// okNote is how approver's OK of a Ready opens its note to the land_by agent: with the commit they saw, when a change was read.
func okNote(r *db.Review, approver string, evidence int64) string {
	who := addr.Ref(approver)
	if evidence != 0 {
		who = fmt.Sprintf("%s's comment %d", who, evidence)
	}
	if r.Tip == "" {
		return fmt.Sprintf("Approved (%s). ", who)
	}
	return fmt.Sprintf("Approved (%s), at %s. ", who, shortID(r.Tip))
}

// heldLine is the line a finish handed to its land_by agent is told by when an OK already holds for its change (s.held), so no Ready
// comes.
func heldLine(tid int64, s screenRead, landBy string) string {
	who := "the owner's OK"
	if s.held.Auto {
		who = "an automatic OK"
	}
	of := ""
	switch {
	case s.held.Rebased:
		of = fmt.Sprintf(" (content %s at %s, rebased from %s)", shortID(s.change.ID), shortID(s.change.Tip), shortID(s.held.Tip))
		if s.held.Why != "" {
			of = fmt.Sprintf(" (content %s at %s, rebased from %s, adapted to main: %s)", shortID(s.change.ID), shortID(s.change.Tip), shortID(s.held.Tip), s.held.Why)
		}
	case s.held.Judged != "":
		of = fmt.Sprintf(" (content %s at %s)", shortID(s.held.Judged), shortID(s.held.Tip))
	}
	return fmt.Sprintf("T%d's change already has %s%s: it goes to %s as is", tid, who, of, addr.Ref(landBy))
}

// heldNote opens the note of a finish whose change an OK already holds for, as the task's history shows it.
func heldNote(s screenRead) string {
	switch {
	case s.held.Auto:
		return "Already has an automatic OK. "
	case s.held.Rebased && s.held.Why != "":
		return "Already has your OK: the approved change rebased, its own lines changed only to fit main (" + s.held.Why + "). "
	case s.held.Rebased:
		return "Already has your OK: the approved change rebased, none of its own lines changed. "
	}
	return "Already has your OK. "
}
