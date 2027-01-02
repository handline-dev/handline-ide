package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
)

// Telling an agent, and what it leaves behind.

func requestIDs(rs []*db.Request) []int64 {
	out := make([]int64, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

// tellBatch tells batch (the tasks no one has told the agent about, in queue order) as one message, held behind a running turn: a task batch
// does not interrupt it. aheadOf is the open head the batch is queued behind; parked says so, else it is a "send now" request jumping that
// head. False when nothing went out.
func (e *Env) tellBatch(q db.Q, agent string, batch []*db.Request, depth int, aheadOf *db.Request, parked bool) bool {
	var rows []*db.Request
	for _, r := range batch {
		if r = must(db.GetRequest(q, r.ID)); r != nil && r.State == "queued" && !r.OnItsWay() { // else retired since it was listed
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return false
	}
	folded := foldedNotices(q, agent)
	var text string
	if len(rows) == 1 {
		text = tellText(q, rows[0], depth, aheadOf, parked, folded, e.imageLines(q, rows[0]), e.carried(q, rows[0]))
	} else {
		text = batchText(q, rows, folded, aheadOf)
	}
	state, _ := e.hand(q, agent, message{rows: rows, folded: folded, text: headed(text, rows...), mode: delivery.Queue, told: func(q db.Q) {
		ahead := rows
		if aheadOf == nil {
			check(db.SetCursor(q, "notify:"+agent, rows[0].ID))
			check(db.SetNotifiedSession(q, agent, e.liveSession(q, agent)))
			ahead = rows[1:]
		}
		for _, r := range ahead { // told to the session that is running: becoming the head is not news
			check(db.MarkToldAhead(q, agent, r.ID, requestIDs(must(db.QueuedFor(q, agent)))))
		}
	}})
	if state == db.SendWaiting {
		return false
	}
	how := ""
	switch {
	case parked:
		how = fmt.Sprintf(" (behind request %d)", aheadOf.ID)
	case aheadOf != nil:
		how = " (send now)"
	}
	if depth > 1 {
		how += fmt.Sprintf(" (%d more waiting)", depth-1)
	}
	for _, r := range rows {
		must(db.AddEvent(q, agent, "notified", db.KV{K: "request_id", V: r.ID}, db.KV{K: "more_waiting", V: depth - 1}))
		e.log("  %s: told about request %d%s", agent, r.ID, how)
	}
	return true
}

// WakeSelection holds exactly the request and notices chosen for one start.
// Choosing it does not mark a request delivered.
type WakeSelection struct {
	Request *db.Request
	Notices []*db.Request
	Depth   int
	Typed   bool
}

// SelectWake is the work a wake would carry. What is still on its way to the session before is settled first: nothing holds a message for it
// any more, and one it may have is not given to the next one too.
func (e *Env) SelectWake(q db.Q, agent string) (selection *WakeSelection, err error) {
	defer Catch(&err)
	if !e.teamRead(q, agent) {
		return nil, nil
	}
	check(e.LandingSweep(q, agent))
	for _, r := range must(db.OnTheWayTo(q, agent)) {
		if r.Sending == db.SendHeld {
			check(db.MarkUnsent(q, r.SendOp.String))
		}
	}
	rows := must(db.SendNowPending(q, agent))
	if head := e.effectiveHead(q, agent); head != nil {
		rows = append([]*db.Request{head}, rows...)
	}
	for _, head := range rows {
		if head.State != "queued" || head.OnItsWay() || e.taskBranchHeld(q, agent, head) {
			continue
		}
		selection = &WakeSelection{Request: head, Depth: must(db.QueueDepth(q, agent)), Typed: e.typedRow(q, head)}
		if !selection.Typed {
			selection.Notices = foldedNotices(q, agent)
		}
		return selection, nil
	}
	return nil, nil
}

// WakeText renders only the chosen request and notices, after delivery is reserved.
func (e *Env) WakeText(q db.Q, agent string, selection *WakeSelection) (text string, err error) {
	defer Catch(&err)
	head := selection.Request
	text = tellText(q, head, selection.Depth, nil, notParked, selection.Notices, e.imageLines(q, head), e.carried(q, head))
	if selection.Typed {
		text = founderText(q, head, e.imageLines(q, head), e.carried(q, head))
	}
	return headed(text, head), nil
}

// RecordWakeTold records the board-side part of a wake's delivery in its finish transaction.
func (e *Env) RecordWakeTold(q db.Q, agent string, request int64, session string) error {
	if request == 0 {
		return nil
	}
	depth, err := db.QueueDepth(q, agent)
	if err != nil {
		return err
	}
	if err := db.SetCursor(q, "notify:"+agent, request); err != nil {
		return err
	}
	if err := db.SetNotifiedSession(q, agent, session); err != nil {
		return err
	}
	_, err = db.AddEvent(q, agent, "notified", db.KV{K: "request_id", V: request}, db.KV{K: "more_waiting", V: depth - 1})
	return err
}

// NotifyCancelled tells an agent that a request it was handed has been closed under it, with delivery's gates; (told, why not).
func (e *Env) NotifyCancelled(q db.Q, row *db.Request, verdict string) (typed bool, why string, err error) {
	defer Catch(&err)
	agent := row.Target
	if e.structuredAgent(agent) {
		typed, why = e.sendWords(q, agent, fmt.Sprintf("cancelled:%d", row.ID), cancelledText(q, row, verdict))
		return typed, why, nil
	}
	return false, addr.Ref(agent) + " has no live session", nil
}

// cancelledText is what an agent is told when a request it was handed is closed under it.
func cancelledText(q db.Q, row *db.Request, verdict string) string {
	held := ""
	if row.Kind.String == "task" {
		if t := taskOf(q, row); t != nil {
			st := must(db.TaskState(q, t))
			held = fmt.Sprintf(", and T%d is %s - `hl task list` shows what you hold", t.ID, st)
		}
	}
	return fmt.Sprintf("%s from %s was cancelled: %s. Stop work on it; it is closed and needs no resolve%s. `hl read %s` shows it.",
		row.Name(q), addr.For(q, row.Target, row.Requester), verdict, held, row.Name(q))
}

func (e *Env) taskBranchHeld(q db.Q, agent string, head *db.Request) bool {
	return head.Kind.String == "task" && e.BranchHeld != nil && e.BranchHeld(q, agent, head.ID) != ""
}
