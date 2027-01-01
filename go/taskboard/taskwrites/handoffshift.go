package taskwrites

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// shiftTask moves who acts on task h.Task from h.From to h.To in tx, change being the write that does it (a new owner, a turn pushed or
// popped): h.From's open requests for it close (why) and its slot frees, and h.To gets the task as its delivery h.RID (none for the
// founder), typed at once (now) or at the front of its queue.
func shiftTask(tx *sql.Tx, tell Teller, h *Handover, why string, now bool, change func() error) error {
	reqs, err := taskRequests(tx, h.Task)
	if err != nil {
		return err
	}
	for _, r := range reqs {
		if r.State == "queued" && r.Target == h.From && r.ID != h.RID {
			told, err := tell.HandoffRetire(tx, r.ID, why)
			if err != nil {
				return err
			}
			if told != nil {
				h.Retired = append(h.Retired, told)
			}
		}
	}
	if err := db.EndHeld(tx, h.Task, h.From); err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	if err := linkHandover(tx, h, now); err != nil {
		return err
	}
	if cur, held, err := db.CurrentTask(tx, h.From); err != nil {
		return err
	} else if held && cur == h.Task {
		h.WasCurrent = true
		const held = false
		if err := db.SetCurrentTask(tx, h.From, 0, held); err != nil {
			return err
		}
	}
	if actor.IsPerson(h.To) { // a task the founder acts on is asked of them, so it is queued; a draft its opener asks them on stays one
		if asked, err := draftAsked(tx, h.Task); err != nil || asked {
			return err
		}
		if _, err := db.SetTaskQueued(tx, h.Task, h.By); err != nil {
			return err
		}
		return syncHandoverStory(tx, h)
	}
	if err := syncHandoverStory(tx, h); err != nil {
		return err
	}
	if _, held, err := db.CurrentTask(tx, h.To); err != nil {
		return err
	} else if !held {
		const held = true
		return db.SetCurrentTask(tx, h.To, h.Task, held)
	}
	return nil
}

func linkHandover(tx *sql.Tx, h *Handover, now bool) error {
	if h.RID == 0 {
		return nil
	}
	if err := db.LinkRequest(tx, h.Task, h.RID); err != nil {
		return err
	}
	if now {
		_, err := db.MarkSendNow(tx, h.RID)
		return err
	}
	return db.PromoteToFront(tx, h.RID)
}
