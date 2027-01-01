package supervisor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// What the task writes (go/taskboard/taskwrites) leave to the telling layer once they have committed: Env satisfies taskwrites.Teller. Nothing
// here is raised to the caller, whose write is done: a failure is logged and the tick is the net.

// CommentChanged tells whom a comment concerns that it was added, edited or deleted (what), now or in each reader's digest (TellComment).
func (e *Env) CommentChanged(tid, mid int64, by, what, text string, now bool, skip []string) {
	if err := e.TellCommentSkipping(e.DB, tid, mid, by, what, text, "", now, skip); err != nil {
		e.log("  telling about the comment on T%d failed: %v", tid, err)
	}
}

// CommentRecipients is whom a comment by `by` on task tid would be told to, by the rule TellCommentSkipping applies; false when there is no such task.
func (e *Env) CommentRecipients(tid int64, by, text string, now bool) (out []taskwrites.Recipient, found bool) {
	var err error
	defer func() {
		if err != nil {
			out, found = nil, false
		}
	}()
	defer Catch(&err)
	row := must(db.GetTask(e.DB, tid))
	if row == nil {
		return nil, false
	}
	check(toldBelow(e.DB, row, by)) // the founder's comment passes their turn before it is told, so it goes to the holder below
	return e.commentRecipients(e.DB, row, by, text, "", now), true
}

// SayOnTask is task.new's say: by's message to the task's person (its Decider), linked to the task it opened, so the chat draws it in
// that task's card.
func (e *Env) SayOnTask(tx *sql.Tx, tid int64, by, text string) (bool, string, func(), error) {
	to, err := addr.Decider(tx, tid)
	if err != nil {
		return false, "", nil, err
	}
	out, err := e.SayVerb(tx, SayVerbIn{Requester: by, Speaker: &by, Target: to, Body: text,
		Effect: func(q db.Q, _ string, rid int64) error {
			if rid == 0 {
				return nil
			}
			return db.LinkRequest(q, tid, rid)
		}})
	if err != nil {
		return false, "", nil, err
	}
	return out.OK, out.Msg, out.After, nil
}

// PassedPause is task.send_now's telling: the agent takes the task it let through the pause now (ActNow).
func (e *Env) PassedPause(agent string) {
	if e.ActNow != nil {
		e.ActNow(agent)
	}
}

// QueueDelivered is what queuing does after its write commits: the task goes out now if its owner is free. It answers the sentence the reply
// carries for the task.
func (e *Env) QueueDelivered(tid int64, by string, queued bool) (msg string) {
	word := "draft"
	if queued {
		word = "queued"
	}
	msg = fmt.Sprintf("task T%d is %s (%s)", tid, word, addr.Ref(by))
	row, err := db.GetTask(e.DB, tid)
	if err != nil || row == nil {
		e.log("  delivering T%d after it was queued failed: %v", tid, err)
		return msg
	}
	got, err := e.QueueDeliver(e.DB, tid, by, queued, row)
	if err != nil {
		e.log("  delivering T%d after it was queued failed: %v", tid, err)
		return msg
	}
	return got
}

// Discarded is what a discard does after it commits: the owner is moved on to its next task and told about it, the says the discard wrote are
// typed, and the owners it freed advance.
func (e *Env) Discarded(owner string, told []db.Notice, freed []string) {
	var out string
	defer e.guard("telling after a discard", &out)
	changed, _, err := e.AdvanceCurrentTask(e.DB, owner)
	if err != nil {
		e.log("  moving %s on after a discard failed: %v", owner, err)
	} else if changed {
		e.Push(e.DB, owner, 0)
	}
	e.deliverUnblocked(e.DB, told, freed)
}

// Released is what a release does after it commits: the owner of a held request is typed to stop (and moved on to
// its next task when a draft parked it), and each queued request it closed is told like any retirement (the target told to stop if it had
// it, the requester told, the queue moved up). It answers a phrase for each, the first line of what the retirement says.
func (e *Env) Released(tid int64, why string, retired []taskwrites.Retired) []string {
	var out string
	defer e.guard("telling after a release", &out)
	said := make([]string, 0, len(retired))
	for _, r := range retired {
		if r.Park {
			e.typeSay(e.DB, r.Target, why+" - it is parked: stop work on it and move on to your next task", db.News("task parked"))
			if changed, _, err := e.AdvanceCurrentTask(e.DB, r.Target); err != nil {
				e.log("  moving %s on after T%d was parked failed: %v", r.Target, tid, err)
			} else if changed {
				e.Push(e.DB, r.Target, 0)
			}
			said = append(said, fmt.Sprintf("%s ended; %s told to stop and moved on", db.MsgName(e.DB, r.RID), addr.Ref(r.Target)))
			continue
		}
		if r.Held {
			e.typeSay(e.DB, r.Target, why+" - stop work on it", db.News("task released"))
			if r.RID == 0 {
				said = append(said, r.Target+" told to stop")
			} else {
				said = append(said, fmt.Sprintf("%s ended; %s told to stop", db.MsgName(e.DB, r.RID), addr.Ref(r.Target)))
			}
			continue
		}
		row, err := db.GetRequest(e.DB, r.RID)
		if err != nil || row == nil {
			e.log("  telling after T%d released request %d failed: %v", tid, r.RID, err)
			continue
		}
		target, _, extra, err := e.closeTell(e.DB, r.RID, row, why)
		if err != nil {
			e.log("  telling after T%d released request %d failed: %v", tid, r.RID, err)
		}
		line := fmt.Sprintf("%s to %s retired", db.MsgName(e.DB, r.RID), addr.Ref(target))
		if len(extra) > 0 {
			line += " (" + strings.Join(extra, "; ") + ")"
		}
		said = append(said, line)
	}
	return said
}

// Cancelled is what the founder's cancel does after it commits, ahead of the discard's own telling: each request it closed is told like any
// cancel (the target told to stop if it had it, the queue moved up), and an owner holding the task without a delivery is
// typed to stop.
func (e *Env) Cancelled(tid int64, by, owner string, stop bool, closed []taskwrites.Retired) {
	var out string
	defer e.guard("telling after a cancel", &out)
	for _, r := range closed {
		row, err := db.GetRequest(e.DB, r.RID)
		if err != nil || row == nil {
			e.log("  telling after T%d was cancelled, request %d failed: %v", tid, r.RID, err)
			continue
		}
		verdict := r.Verdict
		if verdict == "" {
			verdict = CancelVerdict
		}
		if _, _, _, err := e.closeTell(e.DB, r.RID, row, verdict); err != nil {
			e.log("  telling after T%d was cancelled, request %d failed: %v", tid, r.RID, err)
		}
	}
	if stop {
		e.typeSay(e.DB, owner, fmt.Sprintf("T%d discarded by %s - stop work on it", tid, addr.Ref(by)), db.News("task discarded"))
	}
}

// Done is what a done task does after it commits: the owner is moved on
// and pushed its next task, the tasks it was the last blocker of are released, and the says it wrote are typed. A leftover request settled on
// an already done task only types its says.
func (e *Env) Done(tid int64, by, owner string, told []db.Notice, finished bool) {
	const reserved = false
	e.done(tid, by, owner, told, finished, reserved)
}

func (e *Env) DoneReserved(tid int64, by, owner string, told []db.Notice, finished bool) {
	const reserved = true
	e.done(tid, by, owner, told, finished, reserved)
}

func (e *Env) done(tid int64, by, owner string, told []db.Notice, finished, reserved bool) {
	var out string
	defer e.guard("telling after a done", &out)
	var freed []string
	if finished {
		if !reserved {
			e.advanceAfterFinish(e.DB, owner)
		}
		var notices []db.Notice
		notices, freed = e.freeBlockedBy(e.DB, tid, by)
		told = append(told, notices...)
	}
	e.deliverUnblocked(e.DB, told, freed)
	if finished {
		e.tellAssigneeIdle(e.DB, tid, by, owner, told)
	}
}

// TaskAsk routes the request that delivers a task, in the transaction of the write that opens or moves it; in.Within is that write, run once
// the ask is allowed. A handoff types nothing here (its push waits for the commit, after the move, in HandedOver); task.new asks for it.
func (e *Env) TaskAsk(tx *sql.Tx, in taskwrites.AskReq) (*taskwrites.Asked, error) {
	out, err := e.Ask(tx, AskIn{Target: in.To, Body: in.Body, Requester: in.From, Kind: in.Kind, NoCard: in.NoCard, Notify: in.Notify, System: in.System,
		Within: func(_ db.Q, rid int64, _ string) error { return in.Within(rid) }})
	if err != nil {
		return nil, err
	}
	return askedOf(out, in.Notify), nil
}

// askedOf is the answer a write hands back for an ask: the telling runs in After, whose line (what the push said) joins the
// reply, as Finish does.
func askedOf(out *AskOut, notify bool) *taskwrites.Asked {
	return &taskwrites.Asked{OK: out.OK, Msg: out.Message, RID: out.RID, After: func() string {
		if extra := out.After.Run(); extra != "" && out.OK && notify {
			return extra
		}
		return ""
	}}
}

// HandoffRetire closes a request of the old owner's as resolve does for a handoff: done. A request closed in the meantime is left as it is.
func (e *Env) HandoffRetire(tx *sql.Tx, rid int64, verdict string) (func(), error) {
	r, ok, _, err := e.ResolveWrite(tx, ResolveIn{RID: rid, Verdict: verdict})
	if err != nil || !ok {
		return nil, err
	}
	return func() {
		if _, err := e.ResolveTell(e.DB, r); err != nil {
			e.log("  telling after request %d was handed over failed: %v", rid, err)
		}
	}, nil
}

// HandedOver is what a handoff does after it commits: the requests it closed
// are told, the old owner is moved on if it held the task, the new owner is typed the task, and a manager is told when siblings pass work.
func (e *Env) HandedOver(h taskwrites.Handover) (out string) {
	defer e.guard("telling after a handoff", &out)
	var lines []string
	add := func(s string) {
		if s != "" {
			lines = append(lines, s)
		}
	}
	if h.After != nil {
		add(h.After())
	}
	if h.StopHelper {
		state, err := db.GetAgentState(e.DB, h.From)
		if err != nil {
			e.log("  reading %s's session after T%d was taken back failed: %v", h.From, h.Task, err)
		} else if _, open := state.Session(); open {
			e.typeSay(e.DB, h.From, fmt.Sprintf("T%d was taken back by %s - stop work on it", h.Task, addr.Ref(h.By)), db.News("task taken back"))
		}
	}
	if h.WasCurrent && !h.Reserved {
		e.advanceAfterFinish(e.DB, h.From)
	}
	for _, told := range h.Retired {
		told()
	}
	for _, agent := range h.Freed {
		if changed, _, err := e.AdvanceCurrentTask(e.DB, agent); err != nil {
			e.log("  moving %s on after T%d was handed over failed: %v", agent, h.Task, err)
		} else if changed {
			e.Push(e.DB, agent, 0)
		}
	}
	if !actor.IsPerson(h.To) && !h.Deferred { // the founder holds no current task and is not typed at
		add(e.Push(e.DB, h.To, h.RID))
	}
	return strings.Join(lines, "\n")
}

// Edited is what an edit does after it commits: a changed body told to the holder, a task that changed hands sent on, and an
// owner whose last blocker the edit cleared, or whose current task it blocked, moved on.
func (e *Env) Edited(ed taskwrites.Edited) {
	var out string
	defer e.guard("telling after an edit", &out)
	if len(ed.Stopped) > 0 {
		e.Released(ed.Task, fmt.Sprintf("T%d waits on a blocker and will be placed again", ed.Task), ed.Stopped)
	}
	if ed.Body {
		e.tellBodyEdited(e.DB, ed.Task, ed.By)
	}
	if ed.WasOwner != "" {
		e.sendMovedTask(e.DB, ed.Task, ed.WasOwner, ed.By)
	}
	for _, freed := range ed.Freed {
		if freed == "" { // a task nobody holds
			continue
		}
		if changed, _, err := e.AdvanceCurrentTask(e.DB, freed); err != nil {
			e.log("  moving %s on after a block or unblock failed: %v", freed, err)
		} else if changed {
			e.Push(e.DB, freed, 0)
		}
	}
}

// Notified delivers the notices a task write left for the task's opener and assignee.
func (e *Env) Notified(told []db.Notice) {
	var out string
	defer e.guard("telling of a task change", &out)
	e.deliverUnblocked(e.DB, told, nil)
}

// tellBodyEdited: after an edit changed a task's body, the holder is told at once, typed like a say, when the task is being worked.
func (e *Env) tellBodyEdited(q db.Q, tid int64, by string) {
	row := must(db.GetTask(q, tid))
	var latest sql.NullString
	err := q.QueryRow("SELECT json_extract(payload, '$.body.new') FROM events WHERE kind = 'edit_task' AND json_valid(payload) AND "+
		"json_extract(payload, '$.task_id') = ? AND json_type(payload, '$.body') = 'object' ORDER BY id DESC LIMIT 1", tid).Scan(&latest)
	if err == sql.ErrNoRows || row == nil || actor.IsPerson(row.Acting) || row.Acting == db.Gate || row.Acting == by || must(db.TaskState(q, row)) != "doing" {
		return
	}
	check(err)
	e.typeSay(q, row.Acting, fmt.Sprintf("T%d body edited by %s: %s", tid, addr.Ref(by), textsafe.Cut(textsafe.Oneline(latest.String), 400)), db.News("task body edited"))
}

// sendMovedTask: after an edit gave the task to a new owner, the old owner's request for it is taken back and the
// new owner is asked the same brief now, as task.new would; an old owner that had the task in hand is told to stop. No-op if the owner did not change.
func (e *Env) sendMovedTask(q db.Q, tid int64, old, by string) {
	row := must(db.GetTask(q, tid))
	if row == nil || row.Acting == old {
		return
	}
	owner := row.Acting
	var taken []*db.Request
	if live := must(db.LiveDelivery(q, tid, old)); live != nil {
		taken = append(taken, live)
	}
	cur, held := ok2(db.CurrentTask(q, old))
	inHand := held && cur == tid
	for _, r := range taken {
		inHand = inHand || r.DeliveredAt.Valid && r.DeliveredAt.Int64 != 0
	}
	for _, r := range must(db.TaskRequests(q, tid)) { // the board's deliveries still out to old too, not only the one sent on
		if r.Kind.String == "task" && r.Target == old && r.State == "queued" && (db.IsDaemonActor(r.Requester) || len(taken) > 0 && r.ID == taken[0].ID) {
			inHand = inHand || r.DeliveredAt.Valid && r.DeliveredAt.Int64 != 0
			if _, _, err := e.Resolve(q, ResolveIn{RID: r.ID, Verdict: "moved to " + owner, State: "withdrawn"}); err != nil {
				panic(dbFailure{err})
			}
		}
	}
	check(db.EndHeld(q, tid, old))
	if cur, held := ok2(db.CurrentTask(q, old)); held && cur == tid {
		check(db.SetCurrentTask(q, old, 0, false))
		if changed, _, err := e.AdvanceCurrentTask(q, old); err != nil {
			panic(dbFailure{err})
		} else if changed {
			e.Push(q, old, 0)
		}
	}
	if inHand && !actor.IsPerson(old) {
		e.typeSay(q, old, fmt.Sprintf("T%d moved to %s by %s - stop work on it", tid, addr.Ref(owner), addr.Ref(by)), db.News("task moved"))
	}
	if len(taken) > 0 && !actor.IsPerson(owner) {
		asker := db.MoveRequester(taken[0].Requester, row.QueuedBy.String, by)
		if asker != owner { // given to the one who asked: advance starts it as its own below
			out, err := e.Ask(q, AskIn{Target: owner, Body: taken[0].Body, Requester: asker, Kind: "task", OnBehalfOf: true,
				Forward: Forward{Task: tid, Carries: db.ForwardResend, From: taken[0].ID}})
			if err != nil {
				panic(dbFailure{err})
			}
			msg := out.Finish()
			if out.OK {
				e.linkDelivery(q, tid, owner, out.RID)
				e.Push(q, owner, 0)
				return
			}
			e.noteRefusal(q, owner, tid, msg, nil)
		}
		must(db.SetTaskQueued(q, tid, asker)) // the tick tries again, with the title
	}
	if changed, _, err := e.AdvanceCurrentTask(q, owner); err != nil {
		panic(dbFailure{err})
	} else if changed {
		e.Push(q, owner, 0)
	}
}

// ForTemps is whether a task by opens now for agent waits, queued and unsent, for a temp of it, with agent no temp itself and the ask routed as any
// would be: while a temp of agent holds a task and another can start, or while agent is at work on a current task still asking. where says
// whether a temp takes it or, with none able to start, it waits for agent.
func (e *Env) ForTemps(q db.Q, by, agent, device string) (hold bool, where string) {
	defer func() {
		if r := recover(); r != nil {
			hold, where = false, "" // a read that failed asks the agent at once, as before
		}
	}()
	if e.Temps == nil || actor.IsPerson(agent) || landsFor(q, agent) {
		return false, ""
	}
	p := e.Temps.PlacementForNew(agent, device)
	if !p.Auto {
		return false, ""
	}
	if !(p.Seated && p.Room) {
		if (!e.AtWork(agent) && !personChoseCurrent(q, agent)) || !must(db.CurrentTaskStillAsking(q, agent)) {
			return false, ""
		}
	}
	if t := must(team.ReadTeam(q)); !t.Route(by, agent, 0).Allowed { // the ask that is not held says why it is refused
		return false, ""
	}
	if p.Room {
		return true, fmt.Sprintf("queued for %s; a temp of %s takes it", addr.Ref(agent), addr.Ref(agent))
	}
	return true, fmt.Sprintf("queued for %s; it waits for %s, as no temp of it can start now: %s", addr.Ref(agent), addr.Ref(agent), p.NoRoom)
}

// SeatNote is a seat's note to the agent it stands in for: a say, typed once the write commits.
func (e *Env) SeatNote(tx *sql.Tx, seat, agent, body string) (*taskwrites.Asked, error) {
	out, err := e.Say(tx, SayIn{Target: agent, Body: body, Requester: seat})
	if err != nil {
		return nil, err
	}
	return &taskwrites.Asked{OK: out.OK, Msg: out.Message, RID: out.RID, After: func() string {
		out.After.Run()
		if out.OK {
			e.after(out.RID, agent)
		}
		return ""
	}}, nil
}
