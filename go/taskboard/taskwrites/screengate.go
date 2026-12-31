package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/fresheyes"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/landok"
)

// The screen gate: a finish handed to the land_by agent whose change has screen work waits for an OK, whoever asked for it. The daemon
// reads the change from the repo itself; a fix to a screen with a fresh-eyes record takes an automatic OK, anything else is Ready for the
// founder. An OK holds only for the change it was given for, and a later change is judged over the one OK'd.

// screenRead is a finish's change as read before its handoff, with how it stands as a fix.
type screenRead struct {
	repo    string // the folder of the agent's workspace the change was read in: its own, else the first other one that holds it
	lander  string // the land_by agent that lands that repository, "" while the finish is no handoff to one
	change  gitrun.Change
	screen  bool
	drawing bool
	// fix is whether the change (over the OK'd one, okTip, when there is one: only its screen lines, landok.Holds) only edits existing
	// non-test screen files, in at most landok.FixLines lines; why says what is not, else "".
	fix   bool
	lines int
	why   string
	okTip string
	// held is how the task's OK stands for the change (landok.Holds), read with it before the write
	held    landok.Held
	unread  bool       // the change could not be read: due, and no fix
	blocked bool       // the head was attributed to another task
	read    bool       // the agent's repo was read for the change: the land_by agent is told what was found
	found   finishRead // the read, which the finish records
	commits []string   // the change's commits, which a sha the note names is checked against; nil when they could not be listed
	picks   int        // how many of commits are not merges: what a lander picks
	// unknown says why a fix may not take an automatic OK: the folders new to the agent, or that its record
	// could not be read; "" when every folder is known.
	unknown string
}

// goesToLandBy is whether a handoff of task tid to `to` reaches the task's land_by agent, a seat of it included (paths.TakesTask).
func goesToLandBy(q db.Q, tid int64, to string) bool {
	landBy, err := landByOf(q, tid)
	if err != nil || landBy == "" {
		return false
	}
	dest, err := paths.TakesTask(q, to, tid)
	return err == nil && team.Lands(landBy, dest)
}

// routedTo is where a finish handed to `to` goes: the agent that lands the change's repository, else `to`.
func (s screenRead) routedTo(to string) string {
	if s.lander != "" {
		return s.lander
	}
	return to
}

// landerOf is the lander the finish of task tid handed to `to` reaches, its change s read: the land_by agent whose folder holds the
// repository of the change, else the land_by agent `to` is (a seat of it included). "" when `to` is none.
func landerOf(tx db.Q, tid int64, to string, s screenRead) (string, error) {
	if s.lander != "" {
		return s.lander, nil
	}
	return paths.TakesTask(tx, to, tid)
}

// landByOf is the land_by value of the workspace task tid's owner is in: the agents that land its repositories, "" for none.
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

// readScreen reads task tid's change for agent's finish (readFinish, branch the one it names) when `to` is the task's land_by agent; the
// zero screenRead otherwise, or when there is no change (which no OK is then bound to). A change that cannot be read is held as screen
// work that is no fix: the gate fails closed.
func readScreen(q db.Q, home, agent string, tid int64, to, branch string, copy *finishCopy) screenRead {
	if !goesToLandBy(q, tid, to) {
		found, err := readTip(q, home, agent, tid, copy)
		if err != nil && copy != nil {
			return screenRead{unread: true, why: err.Error()}
		}
		return screenRead{found: found}
	}
	s := readChange(q, home, agent, tid, branch, copy)
	if landBy, err := landByOf(q, tid); err == nil {
		s.lander = team.NewRosterOn(q, home).LanderFor(landBy, s.repo)
	}
	return s
}

// readChange is readScreen for a finish that goes to a land_by agent.
func readChange(q db.Q, home, agent string, tid int64, branch string, copy *finishCopy) screenRead {
	repos := team.NewRoster(home).Repos(agent)
	if len(repos) == 0 && copy == nil {
		held, _ := landok.Holds(q, "", tid, gitrun.Change{}) // no change to read: an OK covers it
		return screenRead{held: held}
	}
	f, err := readFinishCopy(q, agent, tid, repos, branch, copy)
	if err != nil {
		return screenRead{repo: f.repo, screen: true, unread: true, read: true, why: "its change could not be read: " + err.Error()}
	}
	if copy != nil {
		if err := f.otherWorkRefusal(q, tid); err != nil {
			return screenRead{blocked: true, why: err.Error()}
		}
	}
	if len(f.commits) == 0 { // none of the task's commits on the branch read: the change recorded before, if any
		f = f.fromRecord(q, tid)
	}
	repo, ch := f.repo, f.change
	held, _ := landok.Holds(q, repo, tid, ch) // what cannot be read holds nothing
	if ch.ID == "" {
		return screenRead{repo: repo, change: gitrun.Change{Branch: ch.Branch, Tip: ch.Tip}, read: true, held: held, found: f}
	}
	ui := db.UIPackagesAt(repo, ch.Tip)
	s := screenRead{repo: repo, change: ch, screen: landok.Screen(ch, ui), read: true, held: held, found: f}
	if held.ReadError {
		s.unread, s.why = true, held.Why
	}
	if cs, err := gitrun.Commits(repo, ch.Base, ch.Tip, true); err == nil {
		for _, c := range cs {
			s.commits = append(s.commits, c.SHA)
			if !c.Merge {
				s.picks++
			}
		}
	}
	judged := ch.Files
	switch {
	case held.Old != nil && held.Judged != ch.ID: // judged over the OK by its screen lines (landok.Holds)
		judged, s.okTip, s.fix, s.lines, s.why = held.Screen, held.Tip, held.Fix, held.Lines, held.Why
		if held.Over != nil {
			s.okTip = held.Over.Tip
		}
	case s.screen:
		s.fix, s.lines, s.why = landok.Fix(judged, ui)
	}
	for _, file := range judged {
		if db.IsScreen(file.Path, nil) && !db.TestPath(file.Path) {
			s.drawing = true
			break
		}
	}
	if s.fix {
		okd := held.Over
		if !held.Owner {
			okd = nil
		}
		s.unknown = unknownFolders(q, repo, agent, tid, judged, okd)
	}
	return s
}

// freshAnswer is the answer of the fresh-eyes record a finish carries, "" for none: a run by agent of the fresh-eyes subagent, recorded by
// its session's hooks after task tid was delivered, whose pictures include every picture the finish attaches, at least two (before and
// after). An agent's own words are never a record.
func freshAnswer(q db.Q, store *attachments.Store, agent string, tid int64, files []attachments.Info) (string, error) {
	var sums []string
	for _, f := range files {
		if !strings.HasPrefix(f.Mime, "image/") {
			continue
		}
		sum, _, err := store.Sum(f.ID)
		if err != nil {
			return "", err
		}
		sums = append(sums, sum)
	}
	if len(sums) < 2 {
		return "", nil
	}
	runs, err := fresheyes.Runs(q, agent, tid)
	if err != nil {
		return "", err
	}
	for _, r := range runs {
		seen := map[string]bool{}
		for _, p := range r.Pictures {
			seen[p] = true
		}
		all := true
		for _, s := range sums {
			all = all && seen[s]
		}
		if all {
			return r.Answer, nil
		}
	}
	return "", nil
}

// picturesRefusal is the refusal of a finish of screen work to the land_by agent that attaches fewer than two pictures, nil otherwise.
func picturesRefusal(q db.Q, tid int64, to string, s screenRead, files []attachments.Info, noScreen string) error {
	if noScreen != "" {
		switch {
		case !goesToLandBy(q, tid, to):
			return rpc.BadParam("no_screen goes with a finish: the handoff to the land_by agent", "no_screen")
		case imageCount(files) > 0:
			return refusal("--no-screen says nothing on a screen changes, so it goes without pictures: give the pictures or the line, not both")
		}
		return nil
	}
	if s.screen && goesToLandBy(q, tid, to) && imageCount(files) < 2 {
		return refusal("screen work needs a before and an after picture of the whole screen (--attach before.png --attach after.png), or --no-screen \"<why nothing on a screen changes>\" when the change draws nothing")
	}
	return nil
}

// imageCount is how many of files are pictures.
func imageCount(files []attachments.Info) int {
	n := 0
	for _, f := range files {
		if strings.HasPrefix(f.Mime, "image/") {
			n++
		}
	}
	return n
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
func screenFields(tx *sql.Tx, tid int64, s screenRead, freshEyes, noScreen string) ([]db.KV, error) {
	words, err := db.RequestWords(tx, tid)
	if err != nil {
		return nil, err
	}
	out := []db.KV{{K: "screen", V: true}, {K: "fix", V: s.fix}, {K: "lines", V: s.lines}}
	for _, f := range [][2]string{{"not_fix", s.why}, {"fresh_eyes", strings.TrimSpace(freshEyes)}, {"no_screen", noScreen}, {"request", words}, {"over", s.okTip}} {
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
	over := ""
	if s.okTip != "" {
		over = " over the OK at " + shortID(s.okTip)
	}
	return fmt.Sprintf("a fix to a screen, %d lines of at most %d%s; content %s at %s", s.lines, landok.FixLines, over, shortID(s.change.ID), shortID(s.change.Tip))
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
	case s.held.Rebased:
		return "Already has your OK: the approved change rebased, none of its screen lines changed. "
	}
	return "Already has your OK. "
}
