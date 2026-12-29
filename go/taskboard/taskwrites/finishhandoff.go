package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// handoffIn is one task.handoff as read before its write; out is what its write did.
type handoffIn struct {
	home         string
	tell         Teller
	tid          int64
	me, to, said string
	screen       screenRead
	sum          readySummary
	freshEyes    string
	noScreen     string // why nothing on a screen changes, given in place of pictures; "" for none
	files        []attachments.Info
	store        *attachments.Store
	agents       []string
	out          handoffOut
}

// handoffOut is what a handoff's write did: the finish gate's answer, the handover and its ask, and the comment it hung on the task (0
// for none).
type handoffOut struct {
	gate    gate
	h       Handover
	asked   *Asked
	comment int64
	person  string // who the turn it put on is, "" for none
}

// note is the handoff's note with what the land_by agent is told of the change.
func (in *handoffIn) note() string {
	return in.said + landNote(in.screen, in.tid, in.said)
}

// toFounder puts the founder's turn on the task, hung on the note as a comment: an agent's handoff to them, or a finish Ready for them;
// a finish that takes an automatic OK goes to the land_by agent instead, its Ready and the OK recorded.
func (in *handoffIn) toFounder(tx *sql.Tx, answers []db.LineAnswer) error {
	tid, g := in.tid, in.out.gate
	if ok, err := hasTask(tx, tid); err != nil || !ok {
		if err != nil {
			return err
		}
		return refusal(fmt.Sprintf("no task T%d", tid))
	}
	body := in.said
	if !g.readies() { // no Ready keeps the summary: the comment does
		body = in.sum.leads(in.said)
	}
	comment, err := db.AddComment(tx, tid, in.me, body)
	if err != nil {
		return err
	}
	in.out.comment = comment
	if err := in.store.AttachComment(tx, comment, in.files); err != nil {
		return err
	}
	if g.kind == gateAuto {
		more, err := in.readyFields(tx, answers)
		if err != nil {
			return err
		}
		if err := db.AddReady(tx, tid, in.me, g.landBy, comment, more...); err != nil {
			return err
		}
		why := "fix"
		if g.noScreen {
			why = "no_screen"
		}
		kv := append([]db.KV{{K: "why", V: why}}, changeFields(in.screen.change.ID, in.screen.change.Tip)...)
		if err := db.AddVerdict(tx, tid, db.AutoVerdictBy, db.VerdictOK, 0, kv...); err != nil {
			return err
		}
		in.out.h, in.out.asked, err = handOff(tx, in.home, in.tell, tid, in.me, g.landBy, fmt.Sprintf("Approved without the owner (%s). %s",
			in.autoWhy(), in.note()), in.agents, notSystem)
		return err
	}
	person := in.to // a handoff to a person is theirs; a Ready is the task's person's
	if !actor.IsPerson(person) {
		if person, err = addr.Decider(tx, tid); err != nil {
			return err
		}
	}
	in.out.person = person
	in.out.h, in.out.asked, err = pushTurn(tx, in.home, in.tell, tid, in.me, person, body, comment, "", "")
	if err != nil || g.kind != gateReady || !in.out.asked.OK || in.out.asked.Reask && !g.replace {
		return err
	}
	more, err := in.readyFields(tx, answers)
	if err != nil {
		return err
	}
	return db.AddReady(tx, tid, in.me, g.landBy, comment, more...)
}

// toCheck hands a finish with screen work to checker, the workspace's screen_check_by agent, in place of the founder's Ready: it passes the
// finish with its own handoff to the land_by agent, which makes the Ready, or hands the task back to its maker. The files go with the
// delivery and the summary stays on the check, for the pass.
func (in *handoffIn) toCheck(tx *sql.Tx, answers []db.LineAnswer, checker string) error {
	g := in.out.gate
	kept := []kv{}
	for _, f := range append(db.AnswersKV(answers), in.sum.fields()...) {
		kept = append(kept, kv{f.K, f.V})
	}
	note := fmt.Sprintf("Design check before the owner sees it: hand it to %s with your own note and the before and after pictures to pass it, or back to %s with a note and "+
		"pictures to send it back.\n\n%s", addr.Ref(g.landBy), addr.Ref(in.me), in.note())
	if in.noScreen != "" {
		note = fmt.Sprintf("Confirm the claim that nothing on a screen changes: %s. To pass, hand it to %s with your own --no-screen line, or with pictures for the owner; to send it back hand it to %s.\n\n%s", in.noScreen, addr.Ref(g.landBy), addr.Ref(in.me), in.note())
	}
	var err error
	in.out.h, in.out.asked, err = handOff(tx, in.home, in.tell, in.tid, in.me, checker, note, in.agents, notSystem, kept...)
	if err != nil || !in.out.asked.OK {
		return err
	}
	if err := in.store.CarryAll(tx, in.out.h.RID, in.files); err != nil {
		return err
	}
	fields := in.sum.fields()
	if in.noScreen != "" {
		fields = append(fields, db.KV{K: "no_screen", V: in.noScreen})
	}
	return addScreenCheck(tx, in.tid, in.me, checkAsked, checker, fields...)
}

// readyFields are what a finish's Ready keeps: the lines it answers, the change and, for a screen finish, its record.
func (in *handoffIn) readyFields(tx *sql.Tx, answers []db.LineAnswer) ([]db.KV, error) {
	s := in.screen
	more := append(append(db.AnswersKV(answers), changeFields(s.change.ID, s.change.Tip)...), in.sum.fields()...)
	if d := landNote(s, in.tid, in.said); d != "" {
		more = append(more, db.KV{K: "delivery", V: d})
	}
	if in.out.gate.replace {
		more = append(more, db.KV{K: db.ReadyReplaces, V: true})
	}
	if s.screen {
		sf, err := screenFields(tx, in.tid, s, in.freshEyes, in.noScreen)
		if err != nil {
			return nil, err
		}
		more = append(more, sf...)
	}
	return more, nil
}

// onward hands the task to `to` with the note; a handoff that makes no Ready keeps what it carries (answers, a summary, files) on its
// event, and the files go with its delivery. A finish an OK already holds for says so first.
func (in *handoffIn) onward(tx *sql.Tx, answers []db.LineAnswer) error {
	var kept []kv
	for _, f := range append(db.AnswersKV(answers), in.sum.fields()...) {
		kept = append(kept, kv{f.K, f.V})
	}
	if len(in.files) > 0 {
		ids := make([]string, len(in.files))
		for i, f := range in.files {
			ids[i] = f.ID
		}
		kept = append(kept, kv{"files", ids})
	}
	note := in.note()
	if in.out.gate.kind == gateHeld {
		note = heldNote(in.screen) + note
	}
	var err error
	in.out.h, in.out.asked, err = handOff(tx, in.home, in.tell, in.tid, in.me, in.to, note, in.agents, notSystem, kept...)
	if err != nil || !in.out.asked.OK {
		return err
	}
	return in.store.CarryAll(tx, in.out.h.RID, in.files)
}

// heldForSteps holds an agent's handoff for the person the task's open later steps are for, whose pass hands it on with the note alone;
// nil when nothing holds it.
func (in *handoffIn) heldForSteps(tx *sql.Tx, answers []db.LineAnswer) (*laterHold, error) {
	if actor.IsPerson(in.me) {
		return nil, nil
	}
	hold, err := holdHandoff(tx, in.home, in.tell, in.tid, in.me, in.to, in.note(), in.agents)
	if err != nil || hold == nil {
		return nil, err
	}
	if len(answers) > 0 || len(in.files) > 0 || in.sum.given() {
		return nil, refusal(fmt.Sprintf("T%d waits for a person first, and a held handoff keeps only its note: hand it off "+
			"without answers, files or a summary, and give them at the done", in.tid))
	}
	return hold, nil
}

// answer is the handoff's answer once its write is done, or the refusal of an ask that was denied.
func (in *handoffIn) answer() (map[string]any, error) {
	tid, g, asked := in.tid, in.out.gate, in.out.asked
	if !asked.OK {
		if g.kind == gateAuto { // all of it rolls back, the automatic OK too: the task stays the worker's, its finish to be tried again
			return nil, refusal(asked.Msg)
		}
		return nil, &rpc.CommitThen{Err: refusal(asked.Msg)}
	}
	msg := asked.Msg
	if asked.Reask && !g.replace { // already on the founder's turn: it moved to this note, nothing is handed over
		return accepted(fmt.Sprintf("T%d: %s", tid, msg), nil), nil
	}
	if g.check != "" {
		return accepted(fmt.Sprintf("T%d goes to %s for a design check before it is Ready for the owner: %s", tid, addr.Ref(g.check), msg), nil), nil
	}
	switch g.kind {
	case gateAuto:
		return accepted(fmt.Sprintf("T%d goes to %s with an automatic approval (%s); the owner can still send it back", tid,
			addr.Ref(g.landBy), in.autoWhy()), nil), nil
	case gateReady:
		msg = fmt.Sprintf("T%d is Ready for %s (comment %d): \"Approve\" hands it to %s, \"Send back\" returns it to you", tid,
			addr.Ref(in.out.person), in.out.comment, addr.Ref(g.landBy))
		if g.why != "" {
			msg += "; it waits for them: " + g.why
		}
		return accepted(msg, nil), nil
	case gateHeld:
		return accepted(heldLine(tid, in.screen, g.landBy)+": "+msg, nil), nil
	}
	return accepted(fmt.Sprintf("T%d handed to %s: %s", tid, addr.Ref(in.to), msg), nil), nil
}

func (in *handoffIn) autoWhy() string {
	if in.out.gate.noScreen {
		return "nothing on a screen changes: " + in.noScreen
	}
	return autoWhy(in.screen)
}
