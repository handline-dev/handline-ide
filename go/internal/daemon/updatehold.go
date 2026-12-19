package daemon

import (
	"sync"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// updateHoldFor bounds how long an Update shows a machine as updating with no word from its app: it covers a slow download and a
// restart, and a machine that never comes back on the new version stops showing it.
const updateHoldFor = 20 * time.Minute

// updateHolds is each machine an Update shows as updating, from the moment it is asked until the machine is heard on another version
// than it ran then.
type updateHolds struct {
	mu   sync.Mutex
	held map[string]*updateHold // by node id
}

// updateHold is the versions a machine ran when its first Update was asked, and when; how many Updates of it are still being asked, and
// whether one was accepted, which no later refusal undoes.
type updateHold struct {
	daemon, app string
	at          time.Time
	asking      int
	accepted    bool
}

// begin holds node as updating while an Update of it is asked, it running daemon and app ("" for one not heard). An Update asked while
// another holds it keeps that hold.
func (h *updateHolds) begin(node, daemon, app string, now time.Time) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == nil {
		h.held = map[string]*updateHold{}
	}
	hold := h.held[node]
	if hold == nil || now.Sub(hold.at) >= updateHoldFor {
		hold = &updateHold{daemon: daemon, app: app, at: now}
		h.held[node] = hold
	}
	hold.asking++
}

// updateAnswer is how an Update was answered.
type updateAnswer bool

const (
	updateAccepted updateAnswer = true
	updateRefused  updateAnswer = false
)

// end is an Update of node answered: accepted keeps the hold; a refusal ends it only when no Update of it was accepted and none is
// still being asked.
func (h *updateHolds) end(node string, answer updateAnswer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	hold := h.held[node]
	if hold == nil {
		return
	}
	hold.asking--
	hold.accepted = hold.accepted || answer == updateAccepted
	if !hold.accepted && hold.asking <= 0 {
		delete(h.held, node)
	}
}

// updating is node's update in progress as node.status says it: its app's own report when it gives one, else preparing while node is
// held and not heard on another version, nil otherwise. A hold ends once node is heard on another daemon or app version ("" is not
// heard, as an app quitting to install is) or updateHoldFor passed.
func (h *updateHolds) updating(node, daemon, app string, report *runner.AppUpdating, now time.Time) *runner.AppUpdating {
	h.mu.Lock()
	defer h.mu.Unlock()
	hold, ok := h.held[node]
	moved := func(was, is string) bool { return was != "" && is != "" && was != is }
	if ok && (moved(hold.daemon, daemon) || moved(hold.app, app) || now.Sub(hold.at) >= updateHoldFor) {
		delete(h.held, node)
		ok = false
	}
	switch {
	case report != nil && report.Valid():
		return report
	case ok:
		return &runner.AppUpdating{Phase: "preparing"}
	}
	return nil
}
