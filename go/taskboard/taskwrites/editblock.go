package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
)

func (e *editRun) removeBlocker(tx *sql.Tx) error {
	if !e.hasUnblock {
		return nil
	}
	delivery, err := db.HoldBlockedOriginal(tx, e.tid)
	if err != nil {
		return err
	}
	if delivery != nil {
		e.done.Stopped = append(e.done.Stopped, Retired{RID: delivery.ID, Target: delivery.Target, Held: true})
	}
	why, err := unblock(tx, e.tid, e.unblockOn, e.me)
	if err != nil {
		return err
	}
	if why != "" {
		return refusal(why)
	}
	if err := e.waitNote(tx, fmt.Sprintf("task T%d no longer waits on T%d", e.tid, e.unblockOn), e.unblockOn); err != nil {
		return err
	}
	left, err := taskBlockers(tx, e.tid)
	if err != nil {
		return err
	}
	discarded := false
	for _, blocker := range left {
		if blocker.Discarded {
			discarded = true
		}
	}
	turns, err := db.Turns(tx, e.tid)
	if err != nil {
		return err
	}
	if !discarded && len(turns) > 0 && turns[len(turns)-1].OnPass == discardHoldTurn {
		popped, err := returnDiscardHold(tx, e.tell, e.tid, e.me, turns)
		if err != nil {
			return err
		}
		if popped.Asked != nil && !popped.Asked.OK {
			return refusal(popped.Asked.Msg)
		}
		e.returned = &popped
	}
	if len(left) > 0 {
		return nil
	}
	t, err := getTask(tx, e.tid)
	if err != nil {
		return err
	}
	e.done.Freed = append(e.done.Freed, t.Acting)
	return nil
}
