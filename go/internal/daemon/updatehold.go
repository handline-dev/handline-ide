package daemon

import (
	"sync"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
)

// updateHoldFor bounds how long an Update shows a machine as updating with no word from its app: it covers a slow download and a
// restart, and a machine that never comes back on the new version stops showing it.
const updateHoldFor = 20 * time.Minute

// updateHolds is each machine an Update shows as updating, from the moment it is asked until the machine is heard updated (updatedTo)
// or its app reports that the update stopped.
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
	reportedBy  string   // app version that reported the update in progress
	release     string   // the release its app was asked to install, "" for none
	reached     *float64 // the furthest share it was said at, nil before one
}

// begin holds node as updating while an Update of it is asked, it running daemon and app ("" for one not heard), its app asked to
// install release ("" for none). An Update asked while another holds it keeps that hold, and what that one waits for.
func (h *updateHolds) begin(node, daemon, app, release string, now time.Time) *updateHold {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held == nil {
		h.held = map[string]*updateHold{}
	}
	hold := h.held[node]
	over := hold == nil || now.Sub(hold.at) >= updateHoldFor
	if !over {
		_, over = updatedTo(hold.daemon, hold.app, hold.release, daemon, app) // arrived, though nobody read it since
	}
	if over {
		hold = &updateHold{daemon: daemon, app: app, release: release, at: now}
		h.held[node] = hold
	}
	hold.asking++
	return hold
}

// updatedTo is the version a machine that ran fromDaemon and fromApp is updated to, now heard on daemon and app; false while it is not.
// An update that asked its app for release is there once both run it, one that asked no app once either is on another version.
func updatedTo(fromDaemon, fromApp, release, daemon, app string) (string, bool) {
	switch {
	case release != "": // a daemon whose build names no release is never behind one
		return release, daemon != "" && app != "" && !nodes.Newer(release, app) && !nodes.Newer(release, nodes.Release(daemon))
	case versionMoved(fromDaemon, daemon):
		return daemon, true
	}
	return app, versionMoved(fromApp, app)
}

// said is report, preparing when the app says nothing now, at the furthest share hold was said at: the percent of one press never goes
// down, though the app counts each phase of it afresh and says none in some.
func (u *updateHold) said(report *runner.AppUpdating) *runner.AppUpdating {
	out := runner.AppUpdating{Phase: "preparing"}
	if report != nil && report.Valid() {
		out = *report
	}
	if out.Fraction != nil && (u.reached == nil || *out.Fraction > *u.reached) {
		u.reached = new(*out.Fraction)
	}
	out.Fraction = u.reached
	return &out
}

// updateAnswer is how an Update was answered.
type updateAnswer bool

const (
	updateAccepted updateAnswer = true
	updateRefused  updateAnswer = false
)

// end is an Update of node answered: accepted keeps the hold; a refusal ends it only when no Update of it was accepted and none is
// still being asked.
func (h *updateHolds) end(node string, hold *updateHold, answer updateAnswer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.held[node] != hold {
		return
	}
	hold.asking--
	hold.accepted = hold.accepted || answer == updateAccepted
	if !hold.accepted && hold.asking <= 0 {
		delete(h.held, node)
	}
}

// holds is whether node is held as updating now.
func (h *updateHolds) holds(node string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.held[node] != nil
}

// appReported tracks reports on arrival, even when nobody asks for node.status during the update.
// A missing app version means no app was heard, as when it quits to install.
func (h *updateHolds) appReported(node, version string, report *runner.AppUpdating) {
	if version == "" {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	hold := h.held[node]
	if hold == nil || (hold.app != "" && hold.app != version) {
		return
	}
	if report != nil && report.Valid() {
		hold.reportedBy = version
	} else if report == nil && hold.reportedBy == version {
		delete(h.held, node)
	}
}

// updating is node's update in progress as node.status says it: while node is held, its app's own report or else preparing, never
// behind what was said before; else the app's report, nil for none. A hold also ends once node is heard updated or updateHoldFor passes.
func (h *updateHolds) updating(node, daemon, app string, report *runner.AppUpdating, now time.Time) *runner.AppUpdating {
	h.mu.Lock()
	defer h.mu.Unlock()
	if hold := h.held[node]; hold != nil {
		if _, there := updatedTo(hold.daemon, hold.app, hold.release, daemon, app); !there && now.Sub(hold.at) < updateHoldFor {
			return hold.said(report)
		}
		delete(h.held, node)
	}
	if report != nil && report.Valid() {
		return report
	}
	return nil
}
