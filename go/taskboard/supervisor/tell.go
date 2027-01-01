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

// SayFinishedNow and SayLeftForSweep are Owed.Told's settled: whether nothing will show a say in a transcript (its launch held at a
// screen), so it is finished now, or the landing sweep finishes it once the session shows it.
const (
	SayFinishedNow  = true
	SayLeftForSweep = false
)

// Owed is what a start owes the message WaitingPrompt gave it: Told once a session took it, Back when none did, so the message is owed
// again and the next start is given it.
type Owed struct {
	Told    func(session string, settled bool) error
	Back    func() error
	Request int64
}

// WaitingPrompt is the message waiting for a parked agent, as the first prompt of the session that resumes or restarts it, and what to record
// once that session is up (Told, called with the session id, "" for a fresh one; q must stay usable until then) or once none took it (Back);
// ok false when nothing waits. It is the tell DeliverQueued would type on the next tick. Marked delivered here, before the launch, for the
// reason tellBatch is.
func (e *Env) WaitingPrompt(q db.Q, agent string) (text string, owed Owed, ok bool, err error) {
	defer Catch(&err)
	if !e.teamRead(q, agent) {
		return "", Owed{}, false, nil
	}
	if head := e.untoldHead(q, agent); head != nil {
		depth := must(db.QueueDepth(q, agent))
		folded := foldedNotices(q, agent)
		text := tellText(q, head, depth, nil, notParked, folded, e.imageLines(q, head), e.carried(q, head))
		typed := e.typedRow(q, head)
		if typed { // the founder's words as his prompt, as the landing sweep looks for them
			folded, text = nil, founderText(q, head, e.imageLines(q, head), e.carried(q, head))
		}
		told := func(session string, settled bool) (err error) {
			defer Catch(&err)
			if session == "" { // a fresh start: its id is the live session's
				session = e.liveSession(q, agent)
			}
			const held = false // a session took it as its prompt
			e.recordTold(q, agent, head, depth, session, nil, notParked, held)
			// A say stays queued for the landing sweep, unless nothing will show it: a launch held at a screen.
			if head.Kind.String == "say" && settled {
				e.FinishSay(q, head)
			}
			check(db.MarkNoticesShown(q, requestIDs(folded), session))
			return nil
		}
		back := func() error {
			if head.DeliveredAt.Valid { // shown before this start, to a session that read it: that stands
				return nil
			}
			return db.ClearDelivered(q, head.ID)
		}
		return e.arrivalLine(q, agent, text, requestOp(head.ID)), Owed{Told: told, Back: back, Request: head.ID}, true, nil
	}
	return "", Owed{}, false, nil
}

// untoldHead is the effective head, or with none the oldest send_now_pending row, marked delivered; nil when nothing is left to mark.
// A task the agent holds stays at the head after it lands and cannot be marked again: its session has it, so the say behind it is what waits.
func (e *Env) untoldHead(q db.Q, agent string) *db.Request {
	rows := must(db.SendNowPending(q, agent))
	if h := e.effectiveHead(q, agent); h != nil {
		rows = append([]*db.Request{h}, rows...)
	}
	for _, r := range rows {
		if e.taskBranchHeld(q, agent, r) {
			continue // not marked: a task whose branch has not reached this machine is left out of the prompt, and told once it has
		}
		if must(db.MarkDelivered(q, r.ID)) {
			return r
		}
	}
	return nil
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
