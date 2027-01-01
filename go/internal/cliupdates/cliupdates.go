// Package cliupdates is a person's update of a vendor's CLI on a device, kept as one action: it holds new sessions of the vendor there,
// waits for the turns under way, runs the update the way the CLI was installed (package cliupdate), and ends. A failure keeps the reason
// as what the action says, and the command and the output as facts only those who may update the device are given; success leaves nothing.
package cliupdates

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/protocol/rpc"
)

// Subject names the action of vendor's CLI on node: one runs at a time, and a resend answers the same row.
func Subject(node, vendor string) string { return node + ":" + vendor }

const (
	updateTool  = false
	installTool = true
)

// Env is what an update asks of the daemon.
type Env struct {
	DB   *sql.DB
	Self string
	Now  func() time.Time
	// Hold keeps new sessions of vendor from starting on node, for cause, until release is called.
	Hold func(node, vendor, cause string) (release func())
	// Busy is the agents of vendor with a turn under way on node; an error is not an empty answer, the update waits.
	Busy func(node, vendor string) ([]string, error)
	// Local runs the update on this machine; Remote asks node's runner to, and says why it could not.
	Local         func(vendor string) cliupdate.Result
	Remote        func(node, vendor string) (cliupdate.Result, string)
	InstallLocal  func(vendor string) cliupdate.Result
	InstallRemote func(node, vendor string) (cliupdate.Result, string)
	// Updated is told of a success while new sessions are still held: the ones open on node run the old version.
	Updated func(node, vendor string)
	// Changed tells list readers when the visible action changes.
	Changed func(node, vendor string)
	// Name is a machine's name as people read it.
	Name func(node string) string
	// Poll is how often the turns are looked at, TurnWait how long they are waited for.
	Poll, TurnWait time.Duration
	// Stop is closed when the daemon stops: the turns are waited for no longer.
	Stop <-chan struct{}
	Log  func(format string, a ...any)

	steps sync.WaitGroup
}

func (e *Env) now() int64 {
	if e.Now != nil {
		return e.Now().Unix()
	}
	return time.Now().Unix()
}

// Start begins the update of vendor's CLI on node for person and answers its action at once. A resend of the request answers the same
// action; one already running for the device and vendor is refused.
func (e *Env) Start(node, vendor, person, requestID string) (actions.Row, error) {
	return e.start(node, vendor, person, requestID, updateTool)
}

// StartInstall runs an installation in the same per-device action slot as an update.
func (e *Env) StartInstall(node, vendor, person, requestID string) (actions.Row, error) {
	return e.start(node, vendor, person, requestID, installTool)
}

// ReplayInstall returns the original action before checking whether the device is currently reachable.
func (e *Env) ReplayInstall(node, vendor, person, requestID string) (actions.Row, bool, error) {
	if requestID == "" {
		return actions.Row{}, false, nil
	}
	row, found, err := actions.ByRequest(e.DB, actions.KindCLIUpdate, requestID)
	if err != nil || !found {
		return row, found, err
	}
	return row, true, validateReplay(row, node, vendor, person, installTool)
}

func validateReplay(row actions.Row, node, vendor, person string, install bool) error {
	previousInstall, _ := row.Facts["install"].(bool)
	previousPerson, _ := row.Facts["person"].(string)
	if row.Subject != Subject(node, vendor) || previousInstall != install || previousPerson != person {
		return rpc.Refused("The request id was already used for another CLI action.", "state", "")
	}
	return nil
}

func (e *Env) start(node, vendor, person, requestID string, install bool) (actions.Row, error) {
	if requestID == "" {
		return actions.Row{}, errors.New("an update needs a request id")
	}
	facts := map[string]any{"node": node, "vendor": vendor, "person": person, "install": install}
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return actions.Row{}, err
	}
	defer func() { _ = tx.Rollback() }()
	row, created, err := actions.Begin(tx, actions.KindCLIUpdate, Subject(node, vendor), requestID, "waiting", facts, e.now())
	if errors.Is(err, actions.ErrRunning) {
		return row, rpc.Refused("The update is under way already.", "state", "")
	}
	if err != nil {
		return row, err
	}
	if !created {
		if err := validateReplay(row, node, vendor, person, install); err != nil {
			return row, err
		}
	}
	if created {
		if err := actions.DismissFailures(tx, actions.KindCLIUpdate, Subject(node, vendor), e.now()); err != nil {
			return row, err
		}
	}
	if err := tx.Commit(); err != nil {
		return row, err
	}
	if !created {
		return row, err
	}
	e.changed(node, vendor)
	e.steps.Add(1)
	go func() { defer e.steps.Done(); e.run(row.ID, node, vendor, install) }()
	return row, nil
}

// Wait waits for the updates under way: the daemon stops after them.
func (e *Env) Wait() { e.steps.Wait() }

func (e *Env) run(id int64, node, vendor string, install bool) {
	name := node
	if e.Name != nil {
		name = e.Name(node)
	}
	verb, stage := "updated", "updating"
	if install {
		verb, stage = "installed", "installing"
	}
	if e.Hold != nil {
		release := e.Hold(node, vendor, "its "+vendor+" is being "+verb)
		defer release()
	}
	if !e.waitForTurns(id, node, vendor) {
		_, _ = actions.End(e.DB, id, actions.Failed, "Agents on "+name+" are still working", e.now())
		e.changed(node, vendor)
		return
	}
	if err := actions.Stage(e.DB, id, stage, e.now()); err != nil {
		e.log("update of %s on %s: %v", vendor, node, err)
		_, _ = actions.End(e.DB, id, actions.Failed, "The update could not begin", e.now())
		e.changed(node, vendor)
		return
	}
	e.changed(node, vendor)
	res := e.perform(node, vendor, install)
	if !res.Failed {
		if !install && e.Updated != nil {
			e.Updated(node, vendor)
		}
		// A success leaves nothing to show.
		if ended, err := actions.End(e.DB, id, actions.Done, "", e.now()); err == nil && ended {
			_ = actions.Dismiss(e.DB, id, e.now())
			e.changed(node, vendor)
		}
		return
	}
	facts := map[string]any{"node": node, "vendor": vendor, "install": install, "before": res.Before, "command": res.Command, "output": cliupdate.Clean(res.Output)}
	if row, err := actions.Get(e.DB, id); err == nil {
		facts["person"] = row.Facts["person"]
	}
	_ = actions.SetFacts(e.DB, id, facts)
	_, _ = actions.End(e.DB, id, actions.Failed, res.Reason, e.now())
	e.changed(node, vendor)
}

func (e *Env) perform(node, vendor string, install bool) cliupdate.Result {
	local, remote := e.Local, e.Remote
	if install {
		local, remote = e.InstallLocal, e.InstallRemote
	}
	if node == e.Self {
		return local(vendor)
	}
	result, why := remote(node, vendor)
	if why != "" {
		return cliupdate.Result{Failed: true, Reason: why}
	}
	return result
}

// waitForTurns waits until no agent of vendor has a turn under way on node, counting them in the action meanwhile; false when they are
// still there after Wait.
func (e *Env) waitForTurns(id int64, node, vendor string) bool {
	poll, wait := e.Poll, e.TurnWait
	if poll == 0 {
		poll = 5 * time.Second
	}
	if wait == 0 {
		wait = 30 * time.Minute
	}
	deadline := time.Now().Add(wait)
	lastCount := -1
	for {
		busy, err := e.Busy(node, vendor)
		if err == nil && len(busy) == 0 {
			return true
		}
		if err != nil {
			e.log("update of %s on %s: who is working could not be read, waiting: %v", vendor, node, err)
		} else if len(busy) != lastCount {
			_ = actions.Count(e.DB, id, 0, int64(len(busy)))
			lastCount = len(busy)
			e.changed(node, vendor)
		}
		if !time.Now().Before(deadline) {
			return false
		}
		select {
		case <-e.Stop:
			return false
		case <-time.After(poll):
		}
	}
}

// Reported ends a failed update that a device then outgrew: when node reports a version of vendor above the one the update began from,
// however it got there (the person updated it by hand, or the app did), the failure is no longer true and goes.
func (e *Env) Reported(node, vendor, version string) {
	row, found, err := actions.Last(e.DB, actions.KindCLIUpdate, Subject(node, vendor))
	if err != nil || !found || row.State != actions.Failed {
		return
	}
	before, _ := row.Facts["before"].(string)
	install, _ := row.Facts["install"].(bool)
	if (install && version != "") || (before != "" && cliupdate.Newer(version, before)) {
		_ = actions.Dismiss(e.DB, row.ID, e.now())
		e.changed(node, vendor)
	}
}

func (e *Env) changed(node, vendor string) {
	if e.Changed != nil {
		e.Changed(node, vendor)
	}
}

func (e *Env) log(format string, a ...any) {
	if e.Log != nil {
		e.Log(format, a...)
	}
}
