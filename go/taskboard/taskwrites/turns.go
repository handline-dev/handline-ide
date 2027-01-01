package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// A turn put on someone is their delivery at once, not a place at the front of a queue.
const typedNow = true

// Turns (docs/design/turns.md): the agent acting on a task, or the founder, puts another on top of it with a comment (task.comment.add
// with turn); the one on top, or the founder, takes its turn off with task.turn.pop, a pass or a send-back, and the task goes back to the one below.

// optText is an optional text param, trimmed: "" when absent.
func optText(p map[string]any, key string) (string, error) {
	v, ok := p[key]
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", rpc.BadParam(key+" is text", key)
	}
	return strings.TrimSpace(textsafe.Text(s)), nil
}

// pushTurn puts `to` on top of task tid in tx, by the agent acting on it or the founder, and delivers the task to `to` (the founder is not
// delivered to: the task is in front of them as theirs to act on). comment is the comment it is handed over with, whose text is ask; 0 for a
// turn the daemon puts on with ask as its own text.
func pushTurn(tx *sql.Tx, home string, tell Teller, tid int64, by, to, ask string, comment int64, onPass, evidence string) (Handover, *Asked, error) {
	return pushTurnPassing(tx, home, tell, tid, by, to, ask, comment, onPass, evidence, "")
}

// pushTurnPassing is pushTurn of a turn whose pass hands the task to passTo (onPass handoff).
func pushTurnPassing(tx *sql.Tx, home string, tell Teller, tid int64, by, to, ask string, comment int64, onPass, evidence, passTo string) (Handover, *Asked, error) {
	return pushTurnOn(tx, home, tell, tid, by, to, ask, comment, onPass, evidence, passTo, reaskTop)
}

// reaskMode says whether a person's turn asked by the one below it rewrites that question (reaskTop) or stacks a turn of its own.
type reaskMode bool

const (
	reaskTop   reaskMode = true
	stackAlone reaskMode = false
)

// pushTurnOn is pushTurnPassing, its person's turn asked again by the one below handled as reask says.
func pushTurnOn(tx *sql.Tx, home string, tell Teller, tid int64, by, to, ask string, comment int64, onPass, evidence, passTo string, reask reaskMode) (Handover, *Asked, error) {
	const system = false
	return pushTurnOnSystem(tx, home, tell, tid, by, to, ask, comment, onPass, evidence, passTo, reask, system)
}

func pushTurnOnSystem(tx *sql.Tx, home string, tell Teller, tid int64, by, to, ask string, comment int64, onPass, evidence, passTo string, reask reaskMode, system bool) (Handover, *Asked, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return Handover{}, nil, err
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return Handover{}, nil, err
	}
	base := ""
	if t != nil {
		if base, err = stackBase(tx, t); err != nil {
			return Handover{}, nil, err
		}
		if len(turns) == 0 && actor.IsPerson(to) && ask != "" && by == base {
			t.Acting = base // a draft's opener asks a person on it
		}
	}
	if why := ownRunRefusal(home, turns, tid, by); why != "" && actor.IsPerson(to) {
		return Handover{}, nil, refusal(why)
	}
	if reask == reaskTop && actor.IsPerson(to) && ask != "" && openRefusal(t, tid) == "" && actor.IsPerson(t.Acting) && len(turns) > 0 && by == Below(turns, base) {
		asked, err := reaskPerson(tx, t, tid, by, ask, comment)
		return Handover{}, asked, err
	}
	if err := authorizeTurn(tx, home, t, tid, by, system); err != nil {
		return Handover{}, nil, err
	}
	if in, err := db.InStack(tx, tid, to); err != nil {
		return Handover{}, nil, err
	} else if in {
		return Handover{}, nil, refusal(fmt.Sprintf("%s already acts on T%d or has a turn below", addr.Ref(to), tid))
	}
	if len(turns) >= db.MaxTurns {
		return Handover{}, nil, refusal(fmt.Sprintf("T%d carries %d turns, the most it may: pop one first", tid, db.MaxTurns))
	}
	h := Handover{Task: tid, By: by, From: t.Acting, To: to, Title: t.Title}
	push := func() error {
		return db.PushTurn(tx, tid, db.Turn{Agent: to, Ask: ask, By: by, Since: time.Now().Unix(), OnPass: onPass, Evidence: evidence, PassTo: passTo, Comment: comment})
	}
	if actor.IsPerson(to) {
		return h, &Asked{OK: true, Msg: "it waits on " + addr.Ref(to)}, shiftTask(tx, tell, &h, "the owner's turn", typedNow, push)
	}
	if tell == nil {
		return Handover{}, nil, fmt.Errorf("a turn to an agent needs the supervisor to route its ask")
	}
	body := fmt.Sprintf("T%d is your turn, from %s: %s", tid, addr.For(tx, to, by), t.Title)
	if ask != "" {
		body += "\n\n" + ask
	}
	asked, err := tell.TaskAsk(tx, AskReq{From: by, To: to, Kind: "task", System: system, Body: body, Within: func(rid int64) error {
		h.RID = rid
		if err := shiftTask(tx, tell, &h, "turn to "+to, true, push); err != nil || comment == 0 {
			return err
		}
		return db.LinkCommentTell(tx, comment, to, rid) // the delivery carries the comment: its tell
	}})
	return h, asked, err
}

func authorizeTurn(tx *sql.Tx, home string, t *task, tid int64, by string, system bool) error {
	if system {
		if why := openRefusal(t, tid); why != "" {
			return refusal(why)
		}
		return nil
	}
	why, err := turnRefusal(tx, home, t, tid, by)
	if err != nil {
		return err
	}
	if why != "" {
		return refusal(why)
	}
	return nil
}

// reaskPerson rewrites the question of the person's turn on top of task t (tid) to ask: the founder's turn is their one question slot on
// the task, so asking again rewrites it.
func reaskPerson(tx *sql.Tx, t *task, tid int64, by, ask string, comment int64) (*Asked, error) {
	changed, err := db.ReaskTopTurn(tx, tid, by, ask, comment)
	if err != nil || !changed {
		return &Asked{OK: true, Msg: addr.Ref(t.Acting) + "'s question is unchanged", Reask: true}, err
	}
	return &Asked{OK: true, Msg: addr.Ref(t.Acting) + "'s turn now hangs on this comment", Reask: true}, nil
}

// stackBase is who task t's turns rest on, who acts on it when none is on top: its owner, but on an agent's draft, which is delivered
// to no one, the agent its opener's word reaches (paths.Reaches), as a comment on the draft is told there.
func stackBase(tx *sql.Tx, t *task) (string, error) {
	opener := t.reporter()
	if k, _, ok := actor.Parse(opener); !ok || k != actor.Agent || actor.IsPerson(t.Owner) {
		return t.Owner, nil
	}
	if st, err := state(tx, t); err != nil || st != "draft" {
		return t.Owner, err
	}
	return paths.Reaches(tx, opener)
}

// draftAsked is whether task tid is a draft its opener put a turn on: asking a person, which leaves it a draft, as Run is the start.
func draftAsked(tx *sql.Tx, tid int64) (bool, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return false, err
	}
	base, err := stackBase(tx, t)
	if err != nil || base == t.Owner {
		return false, err
	}
	turns, err := db.Turns(tx, tid)
	return len(turns) > 0 && turns[0].By == base, err
}

// Below is who acts on a task once its top turn comes off: the turn under it, else its owner.
func Below(turns []db.Turn, owner string) string {
	if len(turns) > 1 {
		return turns[len(turns)-2].Agent
	}
	return owner
}

// openRefusal is why task t is not open for turns, or "".
func openRefusal(t *task, tid int64) string {
	switch {
	case t == nil:
		return fmt.Sprintf("no task T%d", tid)
	case t.done() || t.DiscardedBy.Valid && t.DiscardedBy.String != "":
		return fmt.Sprintf("task T%d is already finished", tid)
	}
	return ""
}

// turnRefusal is why by may not push or pop on task t now, or "": the task is open and by acts on it, or is the task's person or an owner.
func turnRefusal(q db.Q, home string, t *task, tid int64, by string) (string, error) {
	switch why := openRefusal(t, tid); {
	case why != "":
		return why, nil
	case by == t.Acting:
		return "", nil
	case !actor.IsPerson(by):
		return fmt.Sprintf("T%d is %s's turn: only it, the task's person or an owner moves its turns", tid, addr.Ref(t.Acting)), nil
	}
	return personRefusal(q, home, tid, by, "move the turns of")
}

// takeBackRefusal is turnRefusal of a pop, which also lets the agent that put a person's turn on take it back while it is unanswered: a
// pass with a note saying why, of a turn that runs nothing on its pass and is not a Ready's about a pull request (which follows GitHub).
// The maker of any other Ready takes it back so: no verdict. A person's turn is passed or sent back as a confirming act, so any person on the board pops it on an open task (confirmRefusal).
func takeBackRefusal(tx *sql.Tx, home string, t *task, tid int64, by, outcome, note string, turns []db.Turn) (string, error) {
	why, err := turnRefusal(tx, home, t, tid, by)
	if err != nil {
		return "", err
	}
	if why != "" && actor.IsPerson(by) && openRefusal(t, tid) == "" && len(turns) > 0 && actor.IsPerson(turns[len(turns)-1].Agent) {
		return confirmRefusal(tx, tid, by, "pass the turn of")
	}
	if why == "" || t == nil || t.done() || t.DiscardedBy.String != "" || len(turns) == 0 {
		return why, nil
	}
	top := turns[len(turns)-1]
	if !actor.IsPerson(top.Agent) || top.By != by {
		return why, nil
	}
	r, err := db.TaskReview(tx, tid)
	switch {
	case err != nil:
		return "", err
	case r != nil && r.Ready && r.Pull != nil:
		return fmt.Sprintf("T%d is Ready for %s about a pull request: it follows GitHub, so only their answer ends it", tid, addr.Ref(top.Agent)), nil
	case outcome != db.TurnPass:
		return fmt.Sprintf("T%d: you take back the turn you put on %s with a pass, not a send-back", tid, addr.Ref(top.Agent)), nil
	case note == "":
		return fmt.Sprintf("T%d: taking back the turn you put on %s says why in note", tid, addr.Ref(top.Agent)), nil
	case top.OnPass != "" && top.OnPass != db.TurnOnPassRun: // a run proposal's turn comes off with its withdrawal
		return fmt.Sprintf("T%d: the turn you put on %s runs a step on its pass, so only their answer takes it off", tid, addr.Ref(top.Agent)), nil
	}
	return "", nil
}

// Popped is a pop that committed: the move back to the agent below, or the done a passing review closed the task with.
type Popped struct {
	Handover
	Asked *Asked
	Done  *DoneResult
	// Notes is the notice a pop back to a draft's opener types it, in place of a delivery: a draft goes to no one.
	Notes []told
	// hold is a review's pass held behind the task's later steps, told in place of a done.
	hold *laterHold
}

// turnPopMethod is task.turn.pop.
func turnPopMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		outcome, err := text(p, "outcome")
		if err != nil {
			return nil, err
		}
		note, err := optText(p, "note")
		if err != nil {
			return nil, err
		}
		if outcome != db.TurnPass && outcome != db.TurnSendBack {
			return nil, rpc.BadParam(`outcome is "pass" or "send_back"`, "outcome")
		}
		me := c.Caller.Actor()
		if outcome == db.TurnSendBack && note == "" && !actor.IsPerson(me) {
			return nil, rpc.BadParam("a send-back says why in note", "note")
		}
		var popped Popped
		notes := &ownerNotes{tid: tid, by: me}
		out, err := c.Effect(notes.effect(func(tx *sql.Tx) (map[string]any, error) {
			if ready, err := readyNow(tx, tid); err != nil {
				return nil, err
			} else if ready && actor.IsPerson(me) {
				return nil, refusal(readyRefusal(tid))
			}
			if why, err := runTurnRefusal(tx, home, tid); err != nil || why != "" {
				if err != nil {
					return nil, err
				}
				return nil, refusal(why)
			}
			var err error
			if popped, err = popTurn(tx, home, tell, tid, me, outcome, note, 0); err != nil {
				return nil, err
			}
			if popped.Asked != nil && !popped.Asked.OK {
				return nil, &rpc.CommitThen{Err: refusal(popped.Asked.Msg)}
			}
			return accepted(popped.said(), nil), nil
		}))
		popped.tell(tell) // a refused return runs its After
		if err != nil {
			return nil, err
		}
		if c.Caller.Role == "owner" && note != "" { // with no note of theirs, what it wrote is the daemon's words (a gate's refusal)
			notes.keep(c.Server().DB, home, out)
		}
		return out, nil
	}
}

func (p Popped) said() string {
	if p.hold != nil {
		return p.hold.said
	}
	if p.Done != nil {
		return p.Done.Said
	}
	return fmt.Sprintf("T%d is %s's turn again", p.Task, addr.Ref(p.To))
}

// tell is what a committed pop leaves: the task's done told, or the agent below moved on to it.
func (p Popped) tell(tell Teller) {
	if p.hold != nil {
		p.hold.tell(tell, p.Task, p.hold.h.By)
		return
	}
	if p.Done != nil {
		p.Done.Tell(tell, p.Task, p.By)
		return
	}
	if p.Notes != nil {
		tell.Notified(p.Notes)
		return
	}
	if p.Asked != nil {
		p.After = p.Asked.After
		if !p.Asked.OK {
			if p.After != nil {
				p.After()
			}
			return
		}
	}
	tell.HandedOver(p.Handover)
}

// popTurn takes the top turn off task tid in tx: a pass or a send-back (with a note) by the agent whose turn it is or the founder. The task
// goes back to the one below, at the front of its queue (the founder's answer typed at once), with the note as a comment: comment, the
// founder's comment the note already is, or one the pop writes (0). That return is the comment's tell to the one below. A pass of a turn
// pushed with on_pass "done" closes the task instead, by that turn's agent through the done gates; when a gate refuses, the turn still
// comes off with the refusal added to its note.
// Popped.Asked not OK is a refused return: nothing changed.
func popTurn(tx *sql.Tx, home string, tell Teller, tid int64, by, outcome, note string, comment int64) (Popped, error) {
	return popTurnTold(tx, home, tell, tid, by, outcome, note, comment, "")
}

// popTurnTold is popTurn with the words the agent below is typed, told; "" for popTurn's own.
func popTurnTold(tx *sql.Tx, home string, tell Teller, tid int64, by, outcome, note string, comment int64, told string) (Popped, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return Popped{}, err
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return Popped{}, err
	}
	if why, err := takeBackRefusal(tx, home, t, tid, by, outcome, note, turns); err != nil || why != "" {
		if err != nil {
			return Popped{}, err
		}
		return Popped{}, refusal(why)
	}
	if len(turns) == 0 {
		return Popped{}, refusal(fmt.Sprintf("T%d has no turn on it: %s acts on it as its owner", tid, addr.Ref(t.Owner)))
	}
	return popAllowed(tx, home, tell, t, turns, by, outcome, note, comment, told)
}

// popAllowed is popTurnTold on task t's stack of turns, at least one, by a caller who may take the top one off.
func popAllowed(tx *sql.Tx, home string, tell Teller, t *task, turns []db.Turn, by, outcome, note string, comment int64, told string, more ...db.KV) (Popped, error) {
	tid := t.ID
	top := turns[len(turns)-1]
	if !actor.IsPerson(by) && by == top.By && actor.IsPerson(top.Agent) && told == "" {
		told = fmt.Sprintf("T%d is your turn again: you took back the turn you put on %s", tid, addr.Ref(top.Agent))
	}
	base, err := stackBase(tx, t)
	if err != nil {
		return Popped{}, err
	}
	below := Below(turns, base)
	h := Handover{Task: tid, By: by, From: top.Agent, To: below, Title: t.Title}
	step := passStep{h: h, top: top, note: note, comment: comment, told: told}
	if p, done, err := step.run(tx, home, tell, outcome); err != nil || done {
		return p, err
	}
	note, comment, told = step.note, step.comment, step.told
	pop := func() error {
		if note != "" && comment == 0 {
			if comment, err = db.AddComment(tx, tid, by, note); err != nil {
				return err
			}
		}
		if _, _, _, err := db.PopTurn(tx, tid, by, outcome, note, h.RID, comment, more...); err != nil {
			return err
		}
		if comment == 0 || h.RID == 0 {
			return nil
		}
		return db.LinkCommentTell(tx, comment, below, h.RID) // the note reaches the one below on the task's return: its tell
	}
	word := "passed"
	if outcome == db.TurnSendBack {
		word = "sent back"
	}
	if actor.IsPerson(below) {
		return Popped{Handover: h, Asked: &Asked{OK: true}}, shiftTask(tx, tell, &h, "turn "+word, false, pop)
	}
	if tell == nil {
		return Popped{}, fmt.Errorf("task.turn.pop needs the supervisor to route its ask")
	}
	// a person ending a person's turn answers the task's open question; a marked pop (more) is no answer
	answer := len(more) == 0 && actor.IsPerson(by) && actor.IsPerson(top.Agent)
	body := told
	if body == "" {
		body = fmt.Sprintf("T%d is your turn again: %s %s it: %s", tid, addr.Ref(top.Agent), word, t.Title)
		if answer {
			if body, err = answerBody(tx, below, by, note, comment, t, top); err != nil {
				return Popped{}, err
			}
		} else if note != "" {
			body += "\n\n" + note
		}
	}
	if base != t.Owner && below == base { // a draft's opener: told, and nothing is delivered or queued
		if err := pop(); err != nil {
			return Popped{}, err
		}
		return tellOpener(tx, h, body, comment)
	}
	from := by
	if len(more) > 0 && actor.IsPerson(by) { // a person's request is typed past the wait; this return is the daemon's
		from = "daemon"
	}
	// System: the task goes back to an agent that already had it, so no team edge is asked for
	asked, err := tell.TaskAsk(tx, AskReq{From: from, To: below, Kind: "task", System: true, Body: body, Within: func(rid int64) error {
		h.RID = rid
		if err := shiftTask(tx, tell, &h, "turn "+word, answer, pop); err != nil || !answer {
			return err
		}
		return db.PromoteToFront(tx, rid) // the founder's answer is typed at once, as their @-mention is, and still heads the queue
	}})
	return Popped{Handover: h, Asked: asked}, err
}

// tellOpener is a pop back to a draft's opener, who is typed body in place of a delivery; comment is the pop's note.
func tellOpener(tx *sql.Tx, h Handover, body string, comment int64) (Popped, error) {
	rid, err := addSay(tx, h.To, body, notNotice)
	if err != nil {
		return Popped{}, err
	}
	if comment != 0 {
		if err := db.LinkCommentTell(tx, comment, h.To, rid); err != nil {
			return Popped{}, err
		}
	}
	return Popped{Handover: h, Asked: &Asked{OK: true}, Notes: []db.Notice{{RID: rid, To: h.To, Text: body}}}, nil
}

// passStep is what a pop's on_pass step reads and may rewrite before the turn comes off.
type passStep struct {
	h       Handover
	top     db.Turn
	note    string
	comment int64
	told    string
}

// run does what the turn's on_pass asks of this answer; done is whether that ended the pop.
func (s *passStep) run(tx *sql.Tx, home string, tell Teller, outcome string) (Popped, bool, error) {
	tid, by, top := s.h.Task, s.h.By, s.top
	if outcome == db.TurnPass && top.OnPass == db.TurnOnPassDone {
		if hold, err := holdReview(tx, home, tell, tid, by, s.h.To, s.note, s.comment, top); err != nil || hold != nil {
			return Popped{Handover: hold.handover(), Asked: &Asked{OK: true}, hold: hold}, true, err
		}
		res, err := MarkDone(tx, home, top.Agent, DoneIn{Task: tid, Words: top.Evidence, TurnPassed: true})
		var refused *rpc.Error
		switch {
		case err == nil:
			return Popped{Handover: s.h, Done: res}, true, nil
		case errors.As(err, &refused) && refused.Code == "refused":
			s.note = strings.TrimSpace(s.note + " (not closed: " + refused.Message + ")")
			s.comment = 0 // the refusal is news to the one below
		default:
			return Popped{}, true, err
		}
	}
	if top.OnPass != db.TurnOnPassFinish && top.OnPass != db.TurnOnPassHandoff {
		return Popped{}, false, nil
	}
	if err := db.AnswerLater(tx, tid, top.Agent, 0); err != nil { // its person's pass or send-back answers the later steps the turn brought
		return Popped{}, true, err
	}
	if outcome != db.TurnPass {
		return Popped{}, false, nil
	}
	if p, done, err := passHeld(tx, home, tell, tid, by, top, &s.note); err != nil || done { // a pass lets what their agent asked go on
		return p, true, err
	}
	if s.note == "" {
		s.told = fmt.Sprintf("T%d is your turn again: %s did the later steps; finish it with your done", tid, addr.Ref(by))
	}
	return Popped{}, false, nil
}

// answerBody is what the agent below is typed when a person ends a person's turn on task t: their answer to its question, named by its
// comment, not repeated, as the receiver asked it.
func answerBody(tx *sql.Tx, below, by, note string, comment int64, t *task, top db.Turn) (string, error) {
	question := fmt.Sprintf("your question on T%d", t.ID)
	if top.Comment != 0 {
		question = fmt.Sprintf("your question on T%d (comment %d)", t.ID, top.Comment)
	}
	person := addr.Ref(by)
	switch {
	case comment != 0:
		body := fmt.Sprintf("%s answered %s in comment %d: %s", person, question, comment, textsafe.Oneline(note))
		held := top.OnPass == db.TurnOnPassFinish || top.OnPass == db.TurnOnPassHandoff
		hint, err := reviseHint(tx, t.ID, below, note, top, held)
		if hint != "" {
			body += "\n" + hint
		}
		return body, err
	case note != "":
		return fmt.Sprintf("%s answered %s: %s", person, question, textsafe.Oneline(note)), nil
	}
	return fmt.Sprintf("%s passed %s back with no answer", person, question), nil
}

// clearStack empties task tid's turns as an end, a draft or a reopen does, and answers the agents in it, to be told.
func clearStack(tx *sql.Tx, tid int64, by, top string) ([]string, error) {
	turns, err := db.ClearTurns(tx, tid, by, top)
	var who []string
	for _, t := range turns {
		who = append(who, t.Agent)
	}
	return who, err
}

// RetireTurns takes off, in tx, every turn agent holds on an open task, as its retiring does: one on top is sent back to the agent below it
// with the note "retired" (that delivery waits in its queue for the tick), and one lower down, or any with no tell, just goes. It answers
// the tasks it changed.
func RetireTurns(tx *sql.Tx, home string, tell Teller, agent string) ([]int64, error) {
	ids, err := db.IDs(tx, "SELECT DISTINCT u.task_id FROM task_turns u JOIN tasks t ON t.id = u.task_id WHERE u.agent = ? AND "+
		"t.done_evidence IS NULL AND t.discarded_by IS NULL ORDER BY u.task_id", agent)
	if err != nil {
		return nil, err
	}
	for _, tid := range ids {
		acting, err := db.Acting(tx, tid)
		if err != nil {
			return nil, err
		}
		if acting == agent && tell != nil {
			var p Popped
			if p, err = popTurn(tx, home, tell, tid, agent, db.TurnSendBack, "retired", 0); err == nil && p.Asked != nil && !p.Asked.OK {
				err = db.RemoveTurn(tx, tid, agent) // the way back refused: the turn goes all the same, its agent leaving
			}
		} else {
			err = db.RemoveTurn(tx, tid, agent)
		}
		if err != nil {
			return nil, err
		}
	}
	return ids, nil
}
