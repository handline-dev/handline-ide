package daemon

import (
	"cmp"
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
	phase       string   // the furthest phase it was reported or said in, "" before one
	reached     *float64 // the furthest share it was reported or said at, nil before one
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

// heard keeps how far report says the update is, its phase and its share; nothing of a report that is none or not valid.
func (u *updateHold) heard(report *runner.AppUpdating) {
	if report == nil || !report.Valid() {
		return
	}
	if runner.PhaseOrder(report.Phase) > runner.PhaseOrder(u.phase) {
		u.phase = report.Phase
	}
	if report.Fraction != nil {
		u.reach(*report.Fraction)
	}
}

// reach keeps share when it is the furthest of the hold.
func (u *updateHold) reach(share float64) {
	if u.reached == nil || share > *u.reached {
		u.reached = &share
	}
}

// said is what the hold says of the update, report being the app's word now: the furthest phase and share of one press, neither ever
// going back, though the app counts each phase afresh, says no share in some and nothing while it quits to install. An app silent
// after installing is restarting.
func (u *updateHold) said(report *runner.AppUpdating) *runner.AppUpdating {
	u.heard(report)
	if u.phase == runner.PhaseInstalling && (report == nil || !report.Valid()) {
		u.phase = runner.PhaseRestarting
	}
	if u.phase == runner.PhaseRestarting {
		u.reach(1)
	}
	return &runner.AppUpdating{Phase: cmp.Or(u.phase, runner.PhasePreparing), Fraction: u.reached}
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
		hold.heard(report)
	} else if report == nil && hold.reportedBy == version {
		delete(h.held, node)
	}
}

// updating is node's update in progress as node.status says it: while node is held, what its hold says, never behind what was said
// or reported before; else the app's report, nil for none. A hold also ends once node is heard updated or updateHoldFor passes.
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
