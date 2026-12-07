package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// The founder's review of a story's sub-task: db.Review.

// readyFor is the land_by agent an agent's handoff of task tid to `to` is held back from, as a Ready for the founder; "" for a handoff
// that goes as asked. The land_by is the one of the task's owner's workspace, whoever hands it on, and only the agent working the task
// finishes it so. An agent's handoff of a task that is Ready now is refused: only the founder's verdict moves it on, save the Ready's
// maker finishing it again to the land_by agent with another change, which replaces the Ready (replace); so is its handoff to the
// land_by agent while the founder has a turn open on it. s is the task's change as read before (readScreen).
func readyFor(tx *sql.Tx, tid int64, by, to string, reviewFlow bool, s screenRead) (landBy string, replace bool, err error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil || actor.IsPerson(by) {
		return "", false, err // no task: handOff refuses it
	}
	if r, err := db.TaskReview(tx, tid); err != nil {
		return "", false, err
	} else if r != nil && r.Ready {
		return replaceReady(tx, t, r, by, to, s)
	}
	landBy, err = readyForNew(tx, t, by, to, reviewFlow, s)
	return landBy, false, err
}

// replaceReady is the land_by agent a newer finish of task t, Ready now as r, replaces the Ready for: only by the agent that made it,
// still working it under the founder's turn, to the land_by agent, with a change other than the one Ready. The founder's turn is the
// Ready's own; any other person's turn open on it refuses.
func replaceReady(tx *sql.Tx, t *task, r *db.Review, by, to string, s screenRead) (string, bool, error) {
	tid := t.ID
	waits := refusal(fmt.Sprintf("T%d is Ready for the founder: it waits for their Approve or Send back", tid))
	if actor.IsPerson(to) || !goesToLandBy(tx, tid, to) || r.By != by {
		return "", false, waits
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return "", false, err
	}
	base, err := stackBase(tx, t)
	if err != nil {
		return "", false, err
	}
	if Below(turns, base) != by {
		return "", false, waits
	}
	for _, u := range turns[:len(turns)-1] {
		if actor.IsPerson(u.Agent) {
			return "", false, refusal(fmt.Sprintf("T%d has a person's turn open: it goes to %s once they answer it", tid, addr.Ref(to)))
		}
	}
	if s.unread {
		return "", false, refusal(fmt.Sprintf("T%d is Ready for the founder, and this change could not be read to replace it: %s", tid, s.why))
	}
	if s.change.ID == "" {
		return "", false, refusal(fmt.Sprintf("T%d is Ready for the founder and no commit naming it was read: only a newer change replaces the Ready", tid))
	}
	if s.change.ID == r.Content {
		return "", false, refusal(fmt.Sprintf("T%d: this result is already the one Ready", tid))
	}
	landBy, err := landByOf(tx, tid)
	return landBy, true, err
}

// readyForNew is readyFor of a task not Ready now.
func readyForNew(tx *sql.Tx, t *task, by, to string, reviewFlow bool, s screenRead) (string, error) {
	tid := t.ID
	if actor.IsPerson(to) {
		return "", nil
	}
	if !goesToLandBy(tx, tid, to) {
		return "", nil
	}
	if s.unnamed {
		return "", refusal(fmt.Sprintf("no commit on your branch names T%[1]d, so no OK can be bound to this screen work: amend the newest "+
			"commit's subject to end with (T%[1]d) and hand it off again, or leave the branch (git switch --detach origin/main)", tid))
	}
	landBy, err := landByOf(tx, tid)
	if err != nil {
		return "", err
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return "", err
	}
	for _, u := range turns {
		if actor.IsPerson(u.Agent) {
			return "", refusal(fmt.Sprintf("T%d has the founder's turn open: it goes to %s once they answer it", tid, addr.Ref(to)))
		}
	}
	if !s.unread {
		if due, err := db.ReadyDue(tx, tid, reviewFlow, s.screen, s.change.ID); err != nil || !due {
			return "", err
		}
	}
	if t.Acting != by {
		return "", refusal(fmt.Sprintf("T%d goes to the founder before %s: %s, who works it, finishes it",
			tid, addr.Ref(to), addr.Ref(t.Acting)))
	}
	return landBy, nil
}

// readyNow is whether task tid is open and Ready for the founder now.
func readyNow(tx *sql.Tx, tid int64) (bool, error) {
	if t, err := getTask(tx, tid); err != nil || t == nil || t.done() || t.DiscardedBy.String != "" {
		return false, err
	}
	r, err := db.TaskReview(tx, tid)
	return r != nil && r.Ready, err
}

// readyRefusal is the founder's no to any answer of a Ready task but OK, merge or Redo.
func readyRefusal(tid int64) string {
	return fmt.Sprintf("T%d is Ready for you: answer it with Approve or Send back", tid)
}

// readyTask is task tid's review, refused unless the task is Ready now and by may answer the founder's turn on it.
func readyTask(tx *sql.Tx, tid int64, by string) (*db.Review, error) {
	t, err := openTask(tx, tid)
	if err != nil {
		return nil, err
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return nil, err
	}
	if r == nil || !r.Ready {
		return nil, refusal(fmt.Sprintf("T%d is not Ready for you: only a story's sub-task its assignee finished waits for Approve or Send back", tid))
	}
	if why := turnRefusal(t, tid, by); why != "" {
		return nil, refusal(why)
	}
	return r, nil
}

// okMethod is task.ok, "OK, merge": the founder's turn on a Ready task comes off, and the task goes to the land_by agent it waited for,
// with the assignee's result as the note, as the assignee's own handoff would have. Its assignee records it so from the founder's comment.
func okMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		me := c.Caller.Actor()
		evidence, err := okEvidence(p, me)
		if err != nil {
			return nil, err
		}
		shown, err := readyShown(p)
		if err != nil {
			return nil, err
		}
		var (
			h     Handover
			asked *Asked
		)
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			var r *db.Review
			if evidence == 0 {
				r, err = readyTask(tx, tid, me)
			} else {
				r, err = readyFromComment(tx, tid, me, evidence)
			}
			if err == nil {
				err = staleReady(r, shown)
			}
			if err != nil {
				return nil, err
			}
			_, result, err := commentOf(tx, tid, r.Comment)
			if err != nil {
				return nil, err
			}
			if _, _, _, err := db.PopTurn(tx, tid, me, db.TurnPass, "", 0, 0); err != nil {
				return nil, err
			}
			if err := db.AddVerdict(tx, tid, actor.OwnerKey, db.VerdictOK, 0, okFields(r, me, evidence)...); err != nil {
				return nil, err
			}
			if h, asked, err = handOff(tx, tell, tid, me, r.LandBy, okNote(r, evidence)+result+r.Delivery, paths.ListAgents(home), false); err != nil {
				return nil, err
			}
			if !asked.OK { // all of it rolls back: the task stays Ready
				return nil, refusal(asked.Msg)
			}
			return accepted(fmt.Sprintf("T%d is approved: handed to %s to merge", tid, addr.Ref(r.LandBy)), nil), nil
		})
		if err != nil {
			return nil, err
		}
		h.After = asked.After
		tell.HandedOver(h)
		return out, nil
	}
}

// redoMethod is task.redo: the founder sends a Ready task back with a note, kept as their comment, to its assignee or to another agent (to).
func redoMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		note, err := optText(p, "note")
		if err != nil {
			return nil, err
		}
		if note == "" {
			return nil, badParam("a redo says what to change in note", "note")
		}
		pick, err := optText(p, "to")
		if err != nil {
			return nil, err
		}
		if pick != "" && actor.IsPerson(pick) {
			return nil, badParam("to is an agent", "to")
		}
		if pick != "" && !contains(paths.ListAgents(home), pick) {
			return nil, agentNotFound(pick)
		}
		shown, err := readyShown(p)
		if err != nil {
			return nil, err
		}
		me := c.Caller.Actor()
		var (
			comment int64
			sent    *sentBack
		)
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			r, err := skippedTask(tx, tid, me)
			if err != nil {
				return nil, err
			}
			skipped := r != nil
			if !skipped {
				if r, err = readyTask(tx, tid, me); err != nil {
					return nil, err
				}
			}
			if err := staleReady(r, shown); err != nil {
				return nil, err
			}
			if err := claimImages(tx, home, me, note, "", "note"); err != nil {
				return nil, err
			}
			if comment, err = db.AddComment(tx, tid, me, note); err != nil {
				return nil, err
			}
			var said string
			if sent, said, err = sendBack(tx, home, tell, tid, me, note, comment, pick, r, skipped); err != nil {
				return nil, err
			}
			return accepted(said, map[string]any{"comment": comment}), nil
		})
		if err != nil {
			return nil, err
		}
		tell.CommentChanged(tid, comment, me, "added", note, atTurnEnd, sent.after(tell))
		return out, nil
	}
}

// atTurnEnd: a reader mid-turn hears the note at the end of its turn.
const atTurnEnd = false

// notSkipped is sendBack's skipped for a task Ready for the founder.
const notSkipped = false

// sentBack is a committed Send back, and what it leaves for after the commit.
type sentBack struct {
	popped *Popped // the founder's turn came off back to the finisher
	h      Handover
	asked  *Asked
	notes  []told // the finisher told of a Send back given to another agent
	skip   []string
}

// after tells the Send back and answers the agents its deliveries carry the note to.
func (s *sentBack) after(tell Teller) []string {
	if s.popped != nil {
		s.popped.tell(tell)
		return []string{s.popped.To}
	}
	s.h.After = s.asked.After
	tell.HandedOver(s.h)
	if s.notes != nil {
		tell.Notified(s.notes)
	}
	return s.skip
}

// sendBack is the founder's Send back of task tid, Ready (or gone on without them: skipped) as r, with their comment (note): the Redo
// verdict, the finisher's level to every, and the task back to the finisher or, picked, to another agent.
func sendBack(tx *sql.Tx, home string, tell Teller, tid int64, me, note string, comment int64, pick string, r *db.Review, skipped bool) (*sentBack, string, error) {
	finisher, err := db.LevelAgent(tx, r.By) // a temp's work is its agent's
	if err != nil {
		return nil, "", err
	}
	if pick != "" {
		if pick, err = paths.TakesTask(tx, pick, tid); err != nil {
			return nil, "", err
		}
		switch pick {
		case r.LandBy:
			return nil, "", refusal(fmt.Sprintf("T%d: Approve hands it to %s", tid, addr.Ref(r.LandBy)))
		case finisher, r.By:
			pick = ""
		}
	}
	if err := db.AddVerdict(tx, tid, me, db.VerdictRedo, comment); err != nil {
		return nil, "", err
	}
	if err := redoToEvery(tx, home, r.By, tid, me); err != nil {
		return nil, "", err
	}
	in := redoIn{tx: tx, home: home, tell: tell, tid: tid, me: me, note: note, comment: comment, r: r, skipped: skipped}
	if pick == "" {
		return in.toFinisher()
	}
	return in.toOther(pick, finisher)
}

// redoIn is one Send back in its transaction.
type redoIn struct {
	tx       *sql.Tx
	home     string
	tell     Teller
	tid      int64
	me, note string
	comment  int64
	r        *db.Review
	skipped  bool
}

// toFinisher sends the task back to the agent that finished it.
func (in redoIn) toFinisher() (*sentBack, string, error) {
	r, n := in.r, in.r.Redo+1
	told := fmt.Sprintf("T%d sent back by the founder, %d× (comment %d): %s\n\nFirst keep one lesson from this note, what to do differently from "+
		"now on: `hl lesson add \"<the lesson>\" --task T%d`. Then work it again on your branch, and hand it to %s as before: it comes to the "+
		"founder first again.", in.tid, n, in.comment, in.note, in.tid, addr.Ref(r.LandBy))
	if in.skipped {
		h, asked, err := handOff(in.tx, in.tell, in.tid, in.me, r.By, told, paths.ListAgents(in.home), teamRouted)
		if err != nil {
			return nil, "", err
		}
		if !asked.OK {
			return nil, "", refusal(asked.Msg)
		}
		return &sentBack{h: h, asked: asked, skip: []string{h.To}}, fmt.Sprintf("T%d sent back to %s (%d×)", in.tid, addr.Ref(r.By), n), nil
	}
	popped, err := popTurnTold(in.tx, in.home, in.tell, in.tid, in.me, db.TurnSendBack, in.note, in.comment, told)
	if err != nil {
		return nil, "", err
	}
	if popped.Asked != nil && !popped.Asked.OK { // all of it rolls back: the task stays Ready
		return nil, "", refusal(popped.Asked.Msg)
	}
	return &sentBack{popped: &popped}, fmt.Sprintf("T%d sent back to %s (%d×)", in.tid, addr.Ref(popped.To), n), nil
}

// toOther gives the task to pick with the note and the finished change; finisher is only told.
func (in redoIn) toOther(pick, finisher string) (*sentBack, string, error) {
	r, n, tx := in.r, in.r.Redo+1, in.tx
	if !in.skipped { // the founder's turn comes off with no return to the finisher
		top, _, _, err := db.PopTurn(tx, in.tid, in.me, db.TurnSendBack, in.note, 0, in.comment)
		if err != nil {
			return nil, "", err
		}
		if top.OnPass == db.TurnOnPassFinish || top.OnPass == db.TurnOnPassHandoff {
			if err := db.AnswerLater(tx, in.tid, top.Agent, 0); err != nil {
				return nil, "", err
			}
		}
	}
	work := r.Delivery
	if work == "" && r.Tip != "" {
		work = "\n\nThe change the daemon read: tip " + r.Tip
	}
	toNew := fmt.Sprintf("Sent back by the founder, %d× (comment %d), from %s's work: %s%s\n\nContinue on it or start over, as the note says, and hand it "+
		"to %s as before: it comes to the founder first again.", n, in.comment, addr.Ref(finisher), in.note, work, addr.Ref(r.LandBy))
	h, asked, err := handOffTold(tx, in.tell, in.tid, in.me, pick, in.note, toNew, paths.ListAgents(in.home), teamRouted)
	if err != nil {
		return nil, "", err
	}
	if !asked.OK { // all of it rolls back: the task stays Ready
		return nil, "", refusal(asked.Msg)
	}
	if err := db.LinkCommentTell(tx, in.comment, h.To, h.RID); err != nil { // the delivery carries the note
		return nil, "", err
	}
	say := fmt.Sprintf("T%d sent back by the founder, %d× (comment %d), and given to %s: %s", in.tid, n, in.comment, addr.Ref(h.To), in.note)
	rid, err := addSay(tx, finisher, say, notNotice)
	if err != nil {
		return nil, "", err
	}
	s := &sentBack{h: h, asked: asked, notes: []told{{RID: rid, To: finisher, Text: say}}, skip: []string{h.To, finisher}}
	return s, fmt.Sprintf("T%d sent back (%d×) and given to %s", in.tid, n, addr.Ref(h.To)), nil
}

// skippedTask is task tid's review when it went on without the founder (its newest verdict an automatic OK) and by is a person: the
// founder may Redo it while its land_by agent still holds it. nil when it never skipped them.
func skippedTask(tx *sql.Tx, tid int64, by string) (*db.Review, error) {
	if !actor.IsPerson(by) {
		return nil, nil
	}
	r, err := db.TaskReview(tx, tid)
	if err != nil || r == nil || r.Ready || !r.OK || !r.Auto {
		return nil, err
	}
	t, err := getTask(tx, tid)
	switch {
	case err != nil || t == nil:
		return nil, err
	case t.done() || t.DiscardedBy.String != "":
		return nil, refusal(fmt.Sprintf("T%d went on without you and is closed now: open a new task for what to change", tid))
	case t.Acting != r.LandBy:
		return nil, refusal(fmt.Sprintf("T%d went on without you and %s holds it now: answer that first, or say what to change in a comment", tid, addr.Ref(t.Acting)))
	}
	return r, nil
}

// readyReview is the review a person's comment giving task tid to another agent sends back: the task Ready for them; nil when it is not
// Ready, and the comment is a plain assignment.
func readyReview(tx *sql.Tx, tid int64, by string) (*db.Review, error) {
	if ready, err := readyNow(tx, tid); err != nil || !ready {
		return nil, err
	}
	return readyTask(tx, tid, by)
}

// TaskWorks are the kinds of work agent's commits naming task tid are, in the repo it works in: none when they cannot be read, which is
// looked at every time.
func TaskWorks(home, agent string, tid int64) []string {
	cfg, err := team.NewRoster(home).Read(agent)
	repo, _ := cfg["repo"].(string)
	if err != nil || repo == "" {
		return nil
	}
	files, err := gitrun.TaskFiles(repo, tid)
	if err != nil {
		return nil
	}
	return db.WorksOf(files, db.UIPackagesAt(repo, "HEAD"))
}

// redoToEvery puts the agent that finished the task back to every at each kind of work the task is, at once, with the task on the row.
func redoToEvery(tx *sql.Tx, home, agent string, tid int64, by string) error {
	agent, err := db.LevelAgent(tx, agent) // a temp's level is its agent's
	if err != nil {
		return err
	}
	model, err := team.NewRosterOn(tx, home).Model(agent)
	if err != nil {
		return err
	}
	works, err := db.ReadyWorks(tx, tid)
	if err != nil {
		return err
	}
	for _, w := range works {
		l, err := db.ReviewLevel(tx, agent, w, model)
		if err != nil {
			return err
		}
		if l.Level != db.LevelEvery {
			if err := db.SetReviewLevel(tx, agent, w, model, db.LevelEvery, by, "redo", tid); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkReport is what the assignee's handoff of a finished sub-task says of its own check: the lessons it checked, what the fresh look
// missed, and whether the tests passed.
type checkReport struct {
	checked, misses, tests string
}

func reportOf(p map[string]any) (checkReport, error) {
	var r checkReport
	for _, f := range []struct {
		key string
		to  *string
	}{{"checked", &r.checked}, {"misses", &r.misses}, {"tests", &r.tests}} {
		v, err := optText(p, f.key)
		if err != nil {
			return r, err
		}
		*f.to = strings.TrimSpace(v)
	}
	if r.tests != "" && r.tests != "pass" && r.tests != "fail" {
		return r, badParam("tests is pass or fail", "tests")
	}
	return r, nil
}

// fields are the report as the Ready event keeps it, with what the record and the sampling count by.
func (r checkReport) fields(maySkip bool, works []string, model, judgedBy string) []db.KV {
	out := []db.KV{{K: "may_skip", V: maySkip}, {K: "works", V: works}, {K: "model", V: model}, {K: "judged_by", V: judgedBy}}
	for _, f := range [][2]string{{"checked", r.checked}, {"misses", r.misses}, {"tests", r.tests}} {
		if f[1] != "" {
			out = append(out, db.KV{K: f[0], V: f[1]})
		}
	}
	return out
}

// skipsFounder is whether agent's finish of task tid goes on without the founder, by the strictest of its levels at works (judged, its
// kind). Only a clean check, passing tests and no Redo may (maySkip); at 1 in n the first since the level and every n-th after still go.
func skipsFounder(tx *sql.Tx, tid int64, agent string, rep checkReport, works []string, model string) (maySkip, skip bool, level, judged string, err error) {
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return false, false, "", "", err
	}
	maySkip = rep.checked != "" && rep.misses == "" && rep.tests == "pass" && (r == nil || r.Redo == 0)
	levels := make([]db.LevelAt, len(works))
	for i, w := range works {
		if levels[i], err = db.ReviewLevel(tx, agent, w, model); err != nil {
			return false, false, "", "", err
		}
	}
	l := db.Strictest(levels)
	if !maySkip {
		return false, false, l.Level, l.Work, nil
	}
	n := db.LevelEach(l.Level)
	switch n {
	case 0:
		return true, true, l.Level, l.Work, nil
	case 1:
		return true, false, l.Level, l.Work, nil
	}
	done, err := db.MaySkipCount(tx, agent, l.Work, model, l.After)
	return true, done%n != 0, l.Level, l.Work, err
}

// readyShown is the optional ready of task.ok and task.redo: the comment of the Ready the page showed; 0 when not given.
func readyShown(p map[string]any) (int64, error) {
	return optCommentID(p, "ready", "ready must be the Ready's comment number")
}

// optCommentID is the optional comment id p[key]; 0 when not given, bad_request with why when it is not a positive number.
func optCommentID(p map[string]any, key, why string) (int64, error) {
	if p[key] == nil {
		return 0, nil
	}
	n, ok := rpc.AsInt(p[key])
	if !ok || n <= 0 {
		return 0, badParam(why, key)
	}
	return n, nil
}

// staleReady refuses an answer given on a Ready the page showed when a newer one has replaced it.
func staleReady(r *db.Review, shown int64) error {
	if shown != 0 && r.Comment != shown {
		return refusal("a newer result came: look again")
	}
	return nil
}
