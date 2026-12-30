package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// The founder's review of a story's sub-task: db.Review.

// replaceReady is the land_by agent a newer finish of task t, Ready now as r, replaces the Ready for: only by the agent that made it,
// still working it under the founder's turn, to the land_by agent, with a change other than the one Ready. The founder's turn is the
// Ready's own; any other person's turn open on it refuses.
func replaceReady(tx *sql.Tx, t *task, r *db.Review, by, to string, s screenRead) (string, bool, error) {
	tid := t.ID
	waits := refusal(fmt.Sprintf("T%d is Ready for the owner: it waits for their Approve or Send back", tid))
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
		return "", false, refusal(fmt.Sprintf("T%d is Ready for the owner, and this change could not be read to replace it: %s", tid, s.why))
	}
	if s.change.ID == "" {
		return "", false, refusal(fmt.Sprintf("T%d is Ready for the owner and no commit naming it was read: only a newer change replaces the Ready", tid))
	}
	if s.change.ID == r.Content {
		return "", false, refusal(fmt.Sprintf("T%d: this result is already the one Ready", tid))
	}
	landBy, err := landerOf(tx, tid, to, s)
	return landBy, true, err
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

// answeredRefusal is the settled refusal of an answer to a Ready task that already has one: approved or sent back, by the person who
// answered it (no one for an automatic approval). The verdict keeps no device.
func answeredRefusal(tx *sql.Tx, r *db.Review, want string) error {
	end := rpc.Settled{Outcome: "approved", Same: r.Verdict == want, At: r.VerdictAt}
	if r.Verdict == db.VerdictRedo {
		end.Outcome = "sent back"
	}
	if kind, id, ok := actor.Parse(r.VerdictBy); ok && kind == actor.Person {
		end.By, _, _ = team.Named(tx, id)
	}
	return rpc.SettledRefusal(end)
}

// readyTask is task tid's review, refused unless the task is Ready now and by may answer the founder's turn on it.
// A task already answered is settled: want is the verdict this call gives (db.VerdictOK or db.VerdictRedo).
func readyTask(tx *sql.Tx, tid int64, by, want string) (*db.Review, error) {
	r, err := db.TaskReview(tx, tid)
	if err != nil {
		return nil, err
	}
	if r != nil && r.Answered {
		if why, err := approveRefusal(tx, tid, by); err != nil || why != "" { // only who may answer is told how it was answered
			if err != nil {
				return nil, err
			}
			return nil, refusal(why)
		}
		return nil, answeredRefusal(tx, r, want)
	}
	t, err := openTask(tx, tid)
	if err != nil {
		return nil, err
	}
	if r != nil && r.TakenBackBy != "" {
		return nil, refusal(fmt.Sprintf("%s took T%d back: %s", addr.Ref(r.TakenBackBy), tid, r.TakenBack))
	}
	if r == nil || !r.Ready {
		return nil, refusal(fmt.Sprintf("T%d is not Ready for you: only a story's sub-task its assignee finished waits for Approve or Send back", tid))
	}
	if why := openRefusal(t, tid); why != "" {
		return nil, refusal(why)
	}
	if why, err := approveRefusal(tx, tid, by); err != nil || why != "" {
		if err != nil {
			return nil, err
		}
		return nil, refusal(why)
	}
	return r, nil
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
		noReason := note == ""
		if note, err = withImages(p, note); err != nil {
			return nil, err
		}
		if note == "" {
			note = "Sent back without a reason."
		}
		pick, err := optText(p, "to")
		if err != nil {
			return nil, err
		}
		if pick != "" && actor.IsPerson(pick) {
			return nil, rpc.BadParam("to is an agent", "to")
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
				if r, err = readyTask(tx, tid, me, db.VerdictRedo); err != nil {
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
			if sent, said, err = sendBack(tx, home, tell, tid, me, note, comment, pick, r, skipped, noReason); err != nil {
				return nil, err
			}
			return accepted(said, map[string]any{"comment": comment}), nil
		})
		if err != nil {
			return nil, err
		}
		if c.Caller.Role == "owner" {
			keepOwners(c.Server().DB, home, tid, comment, me, out)
		}
		sent.after(tell)
		tell.CommentChanged(tid, comment, me, "added", note, atTurnEnd, sent.carriers())
		return out, nil
	}
}

// atTurnEnd: a reader mid-turn hears the note at the end of its turn.
const atTurnEnd = false

// notSkipped is sendBack's skipped for a task Ready for the founder.
const notSkipped = false

// hasReason means a send-back comment supplies a reason.
const hasReason = false

// sentBack is a committed Send back, and what it leaves for after the commit.
type sentBack struct {
	popped *Popped // the founder's turn came off back to the finisher
	h      Handover
	asked  *Asked
	notes  []told // the finisher told of a Send back given to another agent
	skip   []string
}

// carriers are the agents the Send back's deliveries carry the note to.
func (s *sentBack) carriers() []string {
	if s.popped != nil {
		return []string{s.popped.To}
	}
	return s.skip
}

// after tells the Send back.
func (s *sentBack) after(tell Teller) {
	if s.popped != nil {
		s.popped.tell(tell)
		return
	}
	s.h.After = s.asked.After
	tell.HandedOver(s.h)
	if s.notes != nil {
		tell.Notified(s.notes)
	}
}

// sendBack is the founder's Send back of task tid, Ready (or gone on without them: skipped) as r, with their comment (note): the Redo
// verdict and the task back to the finisher or, picked, to another agent.
func sendBack(tx *sql.Tx, home string, tell Teller, tid int64, me, note string, comment int64, pick string, r *db.Review, skipped, noReason bool) (*sentBack, string, error) {
	finisher, err := paths.KnowsAs(tx, r.By) // a temp's work is its agent's
	if err != nil {
		return nil, "", err
	}
	if pick != "" {
		if pick, err = taskSeat(tx, pick, tid); err != nil {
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
	if err := endMergeGate(tx, home, tid, r); err != nil {
		return nil, "", err
	}
	in := redoIn{tx: tx, home: home, tell: tell, tid: tid, me: me, note: note, comment: comment, r: r, skipped: skipped, noReason: noReason}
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
	noReason bool
}

// toFinisher sends the task back to the agent that finished it.
func (in redoIn) toFinisher() (*sentBack, string, error) {
	r, n := in.r, in.r.Redo+1
	next, err := addr.Decider(in.tx, in.tid)
	if err != nil {
		return nil, "", err
	}
	told := fmt.Sprintf("T%d sent back by %s, %d× (comment %d): %s\n\nFirst keep one lesson from this note, what to do differently from "+
		"now on: `hl lesson add \"<the lesson>\" --task T%d`. Then work it again on your branch, and hand it to %s as before: it comes to "+
		"%s first again.", in.tid, addr.Ref(in.me), n, in.comment, in.note, in.tid, addr.Ref(r.LandBy), addr.Ref(next))
	if in.noReason {
		told = fmt.Sprintf("T%d sent back by %s without a reason (comment %d): %s\n\nRead the comments already on the task and work from them first. Ask on the task only if they do not say what to change. Then work it again and hand it to %s as before: it comes to %s first again.", in.tid, addr.Ref(in.me), in.comment, in.note, addr.Ref(r.LandBy), addr.Ref(next))
	}
	if in.skipped {
		h, asked, err := confirmedHandOff(in.tx, in.tell, in.tid, in.me, r.By, told, told, paths.ListAgents(in.home), teamRouted)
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
	next, err := addr.Decider(tx, in.tid)
	if err != nil {
		return nil, "", err
	}
	toNew := fmt.Sprintf("Sent back by %s, %d× (comment %d), from %s's work: %s%s\n\nContinue on it or start over, as the note says, and hand it "+
		"to %s as before: it comes to %s first again.", addr.Ref(in.me), n, in.comment, addr.Ref(finisher), in.note, work, addr.Ref(r.LandBy), addr.Ref(next))
	if in.noReason {
		toNew = fmt.Sprintf("Sent back by %s without a reason (comment %d), from %s's work: %s%s\n\nRead the comments already on the task and work from them first. Ask on the task only if they do not say what to change. Hand it to %s as before: it comes to %s first again.", addr.Ref(in.me), in.comment, addr.Ref(finisher), in.note, work, addr.Ref(r.LandBy), addr.Ref(next))
	}
	h, asked, err := confirmedHandOff(tx, in.tell, in.tid, in.me, pick, in.note, toNew, paths.ListAgents(in.home), teamRouted)
	if err != nil {
		return nil, "", err
	}
	if !asked.OK { // all of it rolls back: the task stays Ready
		return nil, "", refusal(asked.Msg)
	}
	if err := db.LinkCommentTell(tx, in.comment, h.To, h.RID); err != nil { // the delivery carries the note
		return nil, "", err
	}
	say := fmt.Sprintf("T%d sent back by %s, %d× (comment %d), and given to %s: %s", in.tid, addr.Ref(in.me), n, in.comment, addr.Ref(h.To), in.note)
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
	if err != nil || r == nil || r.Ready || !r.Answered || !r.OK || !r.Auto {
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
	return readyTask(tx, tid, by, db.VerdictRedo)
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
		return 0, rpc.BadParam(why, key)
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

// maxSendBackImages is the pictures a Send back takes, as the contract says.
const maxSendBackImages = 8

// withImages is note with the pictures p's images names written after it as references, so the comment the note becomes names them as
// any text does; claimImages then checks each is a finished upload.
func withImages(p map[string]any, note string) (string, error) {
	why := fmt.Sprintf("images is a list of at most %d attachment ids", maxSendBackImages)
	v, ok := p["images"]
	if !ok || v == nil {
		return note, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) > maxSendBackImages {
		return "", rpc.BadParam(why, "images")
	}
	for _, x := range list {
		id, ok := x.(string)
		if !ok || !attachments.ValidID(id) {
			return "", rpc.BadParam(why, "images")
		}
		note += "\n\n![](attachment:" + id + ")"
	}
	return note, nil
}
