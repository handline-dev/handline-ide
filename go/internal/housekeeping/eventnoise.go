package housekeeping

import (
	"github.com/handline/handline/go/data/db"
)

const (
	// EventNoiseKeepS is how long a hook mirror or a wake failure stays in events.
	EventNoiseKeepS = int64(14 * 24 * 3600)
	// eventNoiseEveryS is how often a settled board is looked at again; a pass that filled its batch comes back on the next tick.
	eventNoiseEveryS = int64(3600)
	eventNoiseBatch  = 5000
)

// EventNoise deletes events of the noise kinds (db.EventNoiseKinds) older than EventNoiseKeepS, a batch per pass, so the table does not
// grow without bound and a daemon that was down catches up. Not cut: rpc_write, which the daily numbers read back 90 days, and every
// kind of a task's history.
type EventNoise struct {
	next int64
}

// Check deletes one batch when one is due.
func (n *EventNoise) Check(q db.Q, now int64) error {
	if now < n.next {
		return nil
	}
	n.next = now + eventNoiseEveryS
	cut, err := db.DeleteEventNoise(q, now-EventNoiseKeepS, eventNoiseBatch)
	if err != nil {
		return err
	}
	if cut == eventNoiseBatch {
		n.next = 0
	}
	return nil
}
