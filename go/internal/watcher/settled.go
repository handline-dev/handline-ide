package watcher

import (
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// SettleAfter is how long the agents of the daemon must all be still before they are settled, in seconds.
const SettleAfter = 2 * 60

// Settled decides when every agent has stopped: none works or is about to (reads.Env.Busy), held for SettleAfter seconds. It tells a
// change of it as for_you.settled, and the phone batches (Batches) read it to show what they hold. Level, not edge: the time the agents
// went still is kept in memory, and a daemon that was down when they did takes it from the newest write of an agent's state.
type Settled struct {
	Reads *reads.Env
	Now   func() int64 // unix seconds; nil is the clock
	mu    sync.Mutex
	since int64 // when the agents went still; 0 while one is busy or before the first look
	told  string
	// looked is whether a first look was taken, which says nothing.
	looked bool
}

// ScanAfterOthers: the first look runs it after the detectors that stand alone.
func (*Settled) ScanAfterOthers() {}

func (*Settled) Name() string { return "settled" }

// Spacing: each run recomputes every agent's view (Spaced).
func (*Settled) Spacing() time.Duration { return HeavySpacing }

// Tables are those the agents' views are read from (Agents).
func (*Settled) Tables() []string { return (&Agents{}).Tables() }

func (w *Settled) now() int64 {
	if w.Now != nil {
		return w.Now()
	}
	return time.Now().Unix()
}

// Since is when the agents went still, 0 while one is busy or before the first look.
func (w *Settled) Since() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.since
}

// State is Since and whether the agents have been still for SettleAfter.
func (w *Settled) State() (since int64, settled bool) {
	since = w.Since()
	return since, since > 0 && w.now()-since >= SettleAfter
}

// Pending is whether the agents have just been still for SettleAfter: no commit says so.
func (w *Settled) Pending() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.looked && w.since > 0 && w.told != settledKey(w.since, w.now()-w.since >= SettleAfter)
}

// settledKey is what a look tells: when the agents went still (0 while busy) and whether that has lasted.
func settledKey(since int64, settled bool) string {
	return fmt.Sprint(since, settled)
}

func (w *Settled) Scan(_ *sql.DB, emit Emit) error {
	busy, updated, err := w.Reads.Busy()
	if err != nil {
		return err
	}
	now := w.now()
	w.mu.Lock()
	switch {
	case busy:
		w.since = 0
	case w.since == 0:
		w.since = now
		if updated > 0 && updated <= now {
			w.since = updated
		}
	}
	since, settled, looked := w.since, w.since > 0 && now-w.since >= SettleAfter, w.looked
	key := settledKey(since, settled)
	changed := w.told != key
	w.looked = true
	w.mu.Unlock()
	if !changed {
		return nil
	}
	if looked {
		if _, err := emit(stream.Entry{Topic: "for_you", Type: "for_you.settled", Title: "agents settled", Data: reads.SettledView(since, settled)}); err != nil {
			return err
		}
	}
	w.mu.Lock()
	w.told = key
	w.mu.Unlock()
	return nil
}
