package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
)

// takeBackReady takes the Ready off a task that now waits on blocker, so the founder is not asked to approve what the team holds; it says
// whether it did. No verdict: the task goes back to the agent under it, whose next handoff makes a new Ready. A Ready about a pull
// request follows GitHub and a question to a person can be answered while the task waits: both stay.
func (e *editRun) takeBackReady(tx *sql.Tx, blocker int64) (bool, error) {
	ready, err := readyNow(tx, e.tid)
	if err != nil || !ready {
		return false, err
	}
	r, err := db.TaskReview(tx, e.tid)
	if err != nil || r.Pull != nil {
		return false, err
	}
	if waits, err := taskBlockers(tx, e.tid); err != nil || len(waits) == 0 { // a finished blocker holds nothing
		return false, err
	}
	on, err := getTask(tx, blocker)
	if err != nil {
		return false, err
	}
	t, err := getTask(tx, e.tid)
	if err != nil {
		return false, err
	}
	turns, err := db.Turns(tx, e.tid)
	if err != nil {
		return false, err
	}
	why := fmt.Sprintf("waits on T%d: %s", blocker, on.Title)
	told := fmt.Sprintf("T%d is your turn again: its Ready for the owner was taken back, as it %s. Look at the result again and, if it "+
		"still stands, hand it to %s as before: that makes a new Ready.", e.tid, why, addr.Ref(r.LandBy))
	popped, err := popAllowed(tx, e.home, e.tell, t, turns, e.me, db.TurnPass, why, 0, told,
		db.KV{K: db.PopForWait, V: true})
	if err != nil {
		return false, err
	}
	if popped.Asked != nil && !popped.Asked.OK {
		return false, refusal(popped.Asked.Msg)
	}
	e.takenOff = &popped
	return true, nil
}
