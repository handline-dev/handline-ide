package supervisor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
)

// Typing the tell and recording what it left behind.

// noteTyped records that request rid was written into session.
func (e *Env) noteTyped(q db.Q, rid int64, session string) {
	check(db.MarkTyped(q, rid, session))
	e.NoteTyped(rid)
}

// recordTold is what a tell the send path took leaves behind. held is a write still waiting behind a running turn: it is not typed
// until SessionWritten says so, or the landing sweep would take it as landed where the vendor keeps no transcript.
func (e *Env) recordTold(q db.Q, agent string, head *db.Request, depth int, session string, aheadOf *db.Request, parked, held bool) {
	more := depth - 1
	typedInto := session // what the request was typed into: the live session when none was given; notified_session takes only what was given
	if typedInto == "" {
		typedInto = e.liveSession(q, agent)
	}
	if !held {
		e.noteTyped(q, head.ID, typedInto)
	}
	if aheadOf == nil {
		check(db.SetCursor(q, "notify:"+agent, head.ID))
		check(db.SetNotifiedSession(q, agent, session))
	} else {
		check(db.MarkToldAhead(q, agent, head.ID, requestIDs(must(db.QueuedFor(q, agent)))))
	}
	must(db.AddEvent(q, agent, "notified", db.KV{K: "request_id", V: head.ID}, db.KV{K: "more_waiting", V: more}))
	how := ""
	switch {
	case parked:
		how = fmt.Sprintf(" (behind request %d)", aheadOf.ID)
	case aheadOf != nil:
		how = " (send now)"
	}
	if more != 0 {
		how += fmt.Sprintf(" (%d more waiting)", more)
	}
	e.log("  %s: told about request %d%s", agent, head.ID, how)
}

func requestIDs(rs []*db.Request) []int64 {
	out := make([]int64, len(rs))
	for i, r := range rs {
		out[i] = r.ID
	}
	return out
}

// tellBatch tells batch (the tasks no one has told the agent about, in queue order) as one message and records each as told. Each is marked
// delivered before the send (it closes withdraw/replace's race) and put back as owed when the send fails. aheadOf is the open head the
// batch is queued behind; parked says so, else it is a "send now" request jumping that head.
func (e *Env) tellBatch(q db.Q, agent string, batch []*db.Request, depth int, aheadOf *db.Request, parked bool) bool {
	lock := e.sendLock(agent)
	lock.Lock()
	defer lock.Unlock()
	var live []*db.Request
	for _, r := range batch {
		if must(db.MarkDelivered(q, r.ID)) { // else retired in the gap since it was listed
			live = append(live, r)
		}
	}
	if len(live) == 0 {
		return false
	}
	folded := foldedNotices(q, agent)
	var text string
	if len(live) == 1 {
		text = tellText(q, live[0], depth, aheadOf, parked, folded, e.imageLines(q, live[0]), e.carried(q, live[0]))
	} else {
		text = batchText(q, live, folded, aheadOf)
	}
	text = e.arrivalLine(q, agent, text, batchOps(live)...)
	// Held behind a running turn: a task batch does not interrupt it. The ledger holds the operation, so a retry writes nothing.
	state, _ := e.sendOnceLocked(q, agent, requestOp(requestIDs(live)...), text, delivery.Queue)
	if state == NotSent {
		for _, r := range live {
			check(db.ClearDelivered(q, r.ID))
		}
		return false
	}
	confirmed := state == Confirmed
	defer func() {
		if confirmed {
			for _, r := range live {
				check(db.MarkLanded(q, r.ID))
			}
		}
	}()
	session := e.liveSession(q, agent)
	check(db.MarkNoticesShown(q, requestIDs(folded), session))
	for n, r := range live {
		if n == 0 {
			told := ""
			if aheadOf == nil {
				told = session
			}
			e.recordTold(q, agent, r, depth, told, aheadOf, parked, state == Held)
			continue
		}
		// Told with the first, to the session that is running: becoming the head is not news.
		if state != Held {
			e.noteTyped(q, r.ID, session)
		}
		check(db.MarkToldAhead(q, agent, r.ID, requestIDs(must(db.QueuedFor(q, agent)))))
		must(db.AddEvent(q, agent, "notified", db.KV{K: "request_id", V: r.ID}, db.KV{K: "more_waiting", V: depth - 1}))
		e.log("  %s: told about request %d (batched with request %d)", agent, r.ID, live[0].ID)
	}
	return true
}

// WakeSelection holds exactly the request and notices chosen for one start.
// Choosing it does not mark a request delivered.
type WakeSelection struct {
	Request     *db.Request
	Notices     []*db.Request
	ShownBefore bool
	Depth       int
	Typed       bool
}

// SelectWake reads the work a wake would carry without changing its delivery state.
func (e *Env) SelectWake(q db.Q, agent string) (selection *WakeSelection, err error) {
	defer Catch(&err)
	if !e.teamRead(q, agent) {
		return nil, nil
	}
	rows := must(db.SendNowPending(q, agent))
	if head := e.effectiveHead(q, agent); head != nil {
		rows = append([]*db.Request{head}, rows...)
	}
	for _, head := range rows {
		if head.State != "queued" || e.taskBranchHeld(q, agent, head) {
			continue
		}
		selection = &WakeSelection{Request: head, ShownBefore: head.DeliveredAt.Valid, Depth: must(db.QueueDepth(q, agent)), Typed: e.typedRow(q, head)}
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
	return e.arrivalLine(q, agent, text, requestOp(head.ID)), nil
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

// WakeTyped sends the in-memory notification after the wake's board transaction commits.
func (e *Env) WakeTyped(request int64) {
	if request != 0 {
		e.NoteTyped(request)
	}
}

// NotifyCancelled tells an agent that a request it was handed has been closed under it, with delivery's gates; (told, why not).
func (e *Env) NotifyCancelled(q db.Q, row *db.Request, verdict string) (typed bool, why string, err error) {
	defer Catch(&err)
	agent := row.Target
	if e.structuredAgent(agent) {
		state, why := e.sendOnce(q, agent, fmt.Sprintf("cancelled:%d", row.ID), cancelledText(q, row, verdict), delivery.Now)
		return state != NotSent, why, nil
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

func idList(ids []int64) string {
	parts := make([]string, len(ids))
	for i, r := range ids {
		parts[i] = strconv.FormatInt(r, 10)
	}
	return strings.Join(parts, ",")
}

func (e *Env) taskBranchHeld(q db.Q, agent string, head *db.Request) bool {
	return head.Kind.String == "task" && e.BranchHeld != nil && e.BranchHeld(q, agent, head.ID) != ""
}
