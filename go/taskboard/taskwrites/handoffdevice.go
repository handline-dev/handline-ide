package taskwrites

import (
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/actor"
)

// letGoDevice lets the device go that h.From's placement kept for the task, when it passes to another agent and no person chose the device;
// once work is begun there, the commits are on that device and it stays.
func letGoDevice(tx *sql.Tx, h *Handover) error {
	if actor.KindOf(h.To) != actor.Agent || h.To == h.From {
		return nil
	}
	task, err := db.GetTask(tx, h.Task)
	if err != nil {
		return err
	}
	unstarted, err := workrefs.Unstarted(tx, h.Task, task.Claim)
	if err != nil || !unstarted {
		return err
	}
	return db.LetGoUnchosenTaskDevice(tx, h.Task)
}
