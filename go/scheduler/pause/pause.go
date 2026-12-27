// Package pause is the founder's switch that holds new work (daemon.pause, daemon.resume): while it is on, the load gate holds every
// start and delivery it holds for the machine's load, with no ceiling and no force-start pass. It is kept in the meta table, so a
// restart keeps it, and it is off unless set.
package pause

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/hold"
)

// Key is the meta row the pause is kept in.
const Key = db.PauseKey

// StartsHeld is every reason no new work starts anywhere at now: the hold (daemon.pause), then no device On; none when work can start. A
// read that fails holds nothing: the switch must never be what stalls work.
func StartsHeld(q db.Q, now time.Time) hold.List {
	var out hold.List
	if r := Held(q, now); !r.None() {
		out = append(out, r)
	}
	var off bool
	if q.QueryRow("SELECT EXISTS (SELECT 1 FROM nodes) AND NOT EXISTS (SELECT 1 FROM nodes WHERE working = 1)").Scan(&off) == nil && off {
		out = append(out, hold.Reason{Kind: hold.NoDeviceOn})
	}
	return out
}

// State is a pause (db.Pause).
type State = db.Pause

// Get is the pause in force at now, nil when there is none (db.GetPause).
func Get(q db.Q, now time.Time) (*State, error) { return db.GetPause(q, now) }

// Set pauses from now until until (0 for until a resume). A pause in force keeps its since.
func Set(q db.Q, now time.Time, until int64) (State, error) {
	s := State{Since: now.Unix(), Until: until}
	if old, err := Get(q, now); err != nil {
		return s, err
	} else if old != nil {
		s.Since = old.Since
	}
	b, _ := json.Marshal(s)
	return s, db.SetMeta(q, Key, string(b))
}

// Clear ends the pause; none in force is fine.
func Clear(q db.Q) error { return db.ClearMeta(q, Key) }

// Held is the hold's reason at now, none when nothing is paused. A read that fails holds nothing: the switch must never be what stalls
// work.
func Held(q db.Q, now time.Time) hold.Reason {
	s, err := Get(q, now)
	if err != nil || s == nil {
		return hold.Reason{}
	}
	return Reason(*s)
}

// Reason is a pause as the reason an agent's status shows.
func Reason(s State) hold.Reason { return hold.Reason{Kind: hold.Paused, Until: s.Until} }
