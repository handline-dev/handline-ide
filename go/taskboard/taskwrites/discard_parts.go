package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/store"
)

// discardable is whether tid may be thrown away by by now: not gone or done already, and not a task a person must decide.
func discardable(tx *sql.Tx, home, by string, tid int64, t *task) error {
	switch {
	case t == nil:
		return refusal(fmt.Sprintf("no task T%d", tid))
	case t.DiscardedBy.Valid && t.DiscardedBy.String != "":
		return refusal(fmt.Sprintf("task T%d is already discarded (%s)", tid, addr.Ref(t.DiscardedBy.String)))
	case t.done():
		return refusal(fmt.Sprintf("task T%d is done - `hl task reopen T%d` if the result was wrong", tid, tid))
	}
	if why, err := personRefusal(tx, home, tid, by, "discard"); err != nil || why != "" {
		if err != nil {
			return err
		}
		return refusal(why)
	}
	return nil
}

// discardBlockers is what tid waits on, refused unless a person discards it: the wait ends with the task. A child blocking its parent does
// not count when a person clears the parent.
func discardBlockers(tx *sql.Tx, tid int64, by string, fromAbove bool) ([]blocker, error) {
	blockers, err := taskBlockers(tx, tid)
	if err != nil {
		return nil, err
	}
	var waits []int64
	for _, b := range blockers {
		if b.Discarded {
			continue
		}
		if !fromAbove || !b.Parent.Valid || b.Parent.Int64 != tid {
			waits = append(waits, b.ID)
		}
	}
	if len(waits) > 0 && !actor.IsPerson(by) {
		return nil, refusal(fmt.Sprintf("task T%d is waiting on %s - it cannot be discarded until they close", tid, taskList(waits)))
	}
	return blockers, nil
}

// cancelLive cancels the requests still out on the task being discarded, and is whether the task is in its holder's hands and the ids of
// the requests it withdrew.
func cancelLive(tx *sql.Tx, d *discarded, t *task, live []linked, by, verdict string) (bool, []any, error) {
	tid := t.ID
	var withdrew []any
	cur, _, err := db.CurrentTask(tx, t.Acting)
	if err != nil {
		return false, nil, err
	}
	delivered := false
	for _, r := range live {
		delivered = delivered || r.DeliveredAt.Valid
	}
	inHand := cur == tid || delivered
	d.sayStop = inHand && !actor.IsPerson(t.Acting) && !delivered
	for _, r := range live {
		if r.State != "queued" {
			continue // landed: held by its agent, told to stop below; nothing to cancel
		}
		plan, err := cancelRequest(tx, r, by, verdict)
		if err != nil {
			return false, nil, err
		}
		if plan == nil {
			return false, nil, refusal(fmt.Sprintf("task T%d not discarded: %s was closed while this ran - nothing to cancel", tid, db.MsgName(tx, r.ID)))
		}
		withdrew = append(withdrew, r.ID)
		if plan.RID != 0 {
			d.cancelled = append(d.cancelled, *plan)
		}
	}
	return inHand, withdrew, nil
}

// openRequestsRefusal is why a task with requests still out is not discarded by someone who may not cancel them.
func openRequestsRefusal(tx *sql.Tx, tid int64, who string, live []linked) error {
	var open []string
	for _, r := range live {
		open = append(open, fmt.Sprintf("%s (with %s)", db.MsgName(tx, r.ID), r.Target))
	}
	if allLanded(live) {
		return refusal(fmt.Sprintf("task T%d is in its holder's hands (%s) - only %s, who it answers to, or the owner can discard it now",
			tid, strings.Join(open, ", "), who))
	}
	return refusal(fmt.Sprintf("task T%d still has a request open: %s - withdraw it first (the owner's discard withdraws it), "+
		"or its target keeps working on thrown-away work", tid, strings.Join(open, ", ")))
}

// endHeld takes the task out of its owners' queues: the landed delivery that asked for it is history from now on.
func endHeld(tx *sql.Tx, tid int64) error {
	_, err := store.ExecRequests(tx, "UPDATE @requests SET queue_order = NULL WHERE state = 'landed' AND kind = 'task' AND queue_order IS NOT NULL "+
		"AND id IN (SELECT request_id FROM task_requests WHERE task_id = ?)", tid)
	return err
}

func taskList(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("T%d", id)
	}
	return strings.Join(parts, ", ")
}

// cancelRequest is the write of a cancel by the founder for one queued request: by's own undelivered one is
// withdrawn (plan.RID 0), any other closes as rejected under verdict. nil when it was closed while this ran. Neither settles the task: the
// discard calling this ends it.
func cancelRequest(tx *sql.Tx, r linked, by, verdict string) (*Retired, error) {
	if r.Requester == by && !r.DeliveredAt.Valid {
		ok, err := db.RetireIfUndelivered(tx, r.ID, "withdrawn", "")
		if err != nil || !ok {
			return nil, err
		}
		if err := addEvent(tx, by, "withdraw", kv{"request_id", r.ID}, kv{"target", r.Target}, kv{"reason", nil}); err != nil {
			return nil, err
		}
		return &Retired{}, nil
	}
	ok, err := db.CloseIfQueued(tx, r.ID, "rejected", verdict)
	if err != nil || !ok {
		return nil, err
	}
	if err := addEvent(tx, r.Requester, "closed_under", kv{"request_id", r.ID}, kv{"target", r.Target}); err != nil {
		return nil, err
	}
	if err := addEvent(tx, by, "cancel", kv{"request_id", r.ID}, kv{"target", r.Target}, kv{"requester", r.Requester}, kv{"delivered", r.DeliveredAt.Valid}); err != nil {
		return nil, err
	}
	return &Retired{RID: r.ID, Requester: r.Requester, Target: r.Target, Delivered: r.DeliveredAt.Valid, Verdict: verdict}, nil
}
