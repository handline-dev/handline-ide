package daemon

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/data/actions"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
)

// updateActionsEvery is how often the master looks at the updates it started and has not seen end.
const updateActionsEvery = 10 * time.Second

// updateStoppedGrace is how long a machine lost from the held ones may still be heard on its new version, which an app that finished
// installing reports a moment after it stops saying it is updating.
const updateStoppedGrace = time.Minute

// updateRows are the update actions this process started while the machine was held as updating: only these can say the machine
// stopped updating, as a hold lost with a restart says nothing. A row maps to when its machine was first seen not held, zero while held.
type updateRows struct {
	mu   sync.Mutex
	seen map[int64]time.Time
}

func (u *updateRows) add(id int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.seen == nil {
		u.seen = map[int64]time.Time{}
	}
	u.seen[id] = time.Time{}
}

func (u *updateRows) has(id int64) bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	_, ok := u.seen[id]
	return ok
}

// stoppedFor is how long row id's machine has not been held (0 while it is, and the first time it is seen not to be).
func (u *updateRows) stoppedFor(id int64, held bool, now time.Time) time.Duration {
	u.mu.Lock()
	defer u.mu.Unlock()
	since := u.seen[id]
	switch {
	case held:
		u.seen[id] = time.Time{}
		return 0
	case since.IsZero():
		u.seen[id] = now
		return 0
	}
	return now.Sub(since)
}

func (u *updateRows) drop(id int64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	delete(u.seen, id)
}

// nodeLabel is the name people know node by, for what an action says of it.
func (d *Daemon) nodeLabel(node string) string {
	name, err := dbpkg.NodeName(d.db, node, d.ownName())
	if err != nil || name == "" {
		return "the machine"
	}
	return name
}

// releaseAsked is the release an Update of node asks its Mac app to install, "" when it asks no app.
func (d *Daemon) releaseAsked(node string) string {
	if node == d.nodes.Self {
		return d.newestVersion()
	}
	return d.nodes.AppBehind(node)
}

// beginUpdateAction records an Update of node that was accepted, as an action that runs until the machine is heard updated (updatedTo), or
// it is seen to have stopped. A machine already updating keeps its action.
func (d *Daemon) beginUpdateAction(node, daemon, app, release string) {
	facts := map[string]any{"from_daemon": daemon, "from_app": app, "release": release}
	row, created, err := actions.Begin(d.db, actions.KindUpdate, node, "", "preparing", facts, time.Now().Unix())
	if err != nil && !errors.Is(err, actions.ErrRunning) {
		d.cfg.Log("update: the update of %s was not recorded: %v", node, err)
		return
	}
	if created {
		d.updateRows.add(row.ID)
	}
}

// updateAsked follows an Update node was asked and took: its action begins, and its row is looked at again once its hold runs out, as
// nothing else may tell the master's own row.
func (d *Daemon) updateAsked(node, daemon, app, release string) {
	d.beginUpdateAction(node, daemon, app, release)
	time.AfterFunc(updateHoldFor, func() {
		select {
		case <-d.stop:
		default:
			d.nodesChanged()
		}
	})
}

// carriedUpdateAsked is updateAsked for a machine asked to update for a press on another of its person's machines: it is held as
// updating from now, as a pressed one is.
func (d *Daemon) carriedUpdateAsked(node string) {
	daemon, app := d.versionsOn(node)
	release := d.releaseAsked(node)
	hold := d.updates.begin(node, daemon, app, release, time.Now())
	d.updates.end(node, hold, updateAccepted)
	d.updateAsked(node, daemon, app, release)
	d.nodesChanged()
}

// dismissFailedUpdates hides how earlier Updates of nodes failed: a new press reached them, and one that waits, or finds them updated
// already, begins no action to replace it.
func (d *Daemon) dismissFailedUpdates(nodes []string) {
	if len(nodes) == 0 {
		return
	}
	rows, err := actions.Of(d.db, actions.KindUpdate, actions.Failed)
	if err != nil {
		d.cfg.Log("update: the earlier failures were not read: %v", err)
		return
	}
	for _, row := range rows {
		if row.DismissedAt != 0 || !slices.Contains(nodes, row.Subject) {
			continue
		}
		if err := actions.Dismiss(d.db, row.ID, time.Now().Unix()); err != nil {
			d.cfg.Log("update: an earlier failure of %s was not cleared: %v", row.Subject, err)
		}
	}
}

// updateActionsLoop settles the update actions on a tick: a level check, as an update outlives the call that asked it and the daemon
// that ran it.
func (d *Daemon) updateActionsLoop() {
	defer d.wg.Done()
	t := time.NewTicker(updateActionsEvery)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		if err := d.settleUpdates(time.Now()); err != nil {
			d.cfg.Log("update: the updates under way were not settled: %v", err)
		}
	}
}

// settleUpdates ends each running update action whose machine was heard updated (done), or that was seen to stop or did not
// come back in time (failed with why), and says which stage the others are in.
func (d *Daemon) settleUpdates(now time.Time) error {
	d.endOldPairings(now)
	if err := d.settleMakeMain(now); err != nil {
		return err
	}
	rows, err := actions.Of(d.db, actions.KindUpdate, actions.Running)
	if err != nil {
		return err
	}
	for _, row := range rows {
		node := row.Subject
		daemon, app := d.versionsOn(node)
		name := d.nodeLabel(node)
		fromDaemon, _ := row.Facts["from_daemon"].(string)
		fromApp, _ := row.Facts["from_app"].(string)
		release, _ := row.Facts["release"].(string)
		version, there := updatedTo(fromDaemon, fromApp, release, daemon, app)
		var state, said string
		switch {
		case there:
			state, said = actions.Done, fmt.Sprintf("%s updated to %s.", name, version)
		case now.Sub(time.Unix(row.StartedAt, 0)) >= updateHoldFor:
			state, said = actions.Failed, fmt.Sprintf("%s did not come back on the new version within %d minutes.", name, int(updateHoldFor/time.Minute))
		case d.updateRows.has(row.ID) && d.updateRows.stoppedFor(row.ID, d.updates.holds(node), now) >= updateStoppedGrace:
			old := orVersion(daemon, app)
			if app != "" && nodes.Newer(release, app) { // the daemon may be there already: the app is what stayed
				old = app
			}
			state, said = actions.Failed, fmt.Sprintf("%s stopped updating and still runs %s.", name, old)
		}
		if state == "" {
			if err := d.countUpdate(row, now); err != nil {
				return err
			}
			continue
		}
		if _, err := actions.End(d.db, row.ID, state, said, now.Unix()); err != nil {
			return err
		}
		d.updateRows.drop(row.ID)
		d.nodesChanged()
	}
	return nil
}

// updatePercent is the unit an update's progress is counted in: its app's fraction, in whole percents.
const updatePercent = 100

// countUpdate follows what the machine's app says of its update onto the row: the phase it is in, and how far in it when it says (a phase
// that gives no fraction counts nothing).
func (d *Daemon) countUpdate(row actions.Row, now time.Time) error {
	f := d.nodeFacts(row.Subject)
	if f.Updating == nil {
		return nil
	}
	changed := false
	if f.Updating.Phase != row.Stage {
		if err := actions.Stage(d.db, row.ID, f.Updating.Phase, now.Unix()); err != nil {
			return err
		}
		changed = true
	}
	if fraction := f.Updating.Fraction; fraction != nil {
		done := int64(math.Round(*fraction * updatePercent))
		if changed || row.Progress == nil || row.Progress.Done != done {
			if err := actions.Count(d.db, row.ID, done, updatePercent); err != nil {
				return err
			}
			changed = true
		}
	}
	if changed {
		d.nodesChanged()
	}
	return nil
}

// versionMoved is whether a machine ran was and is heard on another version now; a version not known on either side moved nothing.
func versionMoved(was, is string) bool { return was != "" && is != "" && was != is }

// orVersion is the first version that is known.
func orVersion(versions ...string) string {
	for _, v := range versions {
		if v != "" {
			return v
		}
	}
	return "its old version"
}

// makeMainWait is how long a make-main action may run on a master that is still the master: a machine that took over has this master
// hand over and step down within runner.HandoverWait twice over.
const makeMainWait = 3 * runner.HandoverWait

// settleMakeMain ends a make-main action this daemon still runs as failed once the handover had time to finish: it is still the main
// computer, so the other machine did not take over.
func (d *Daemon) settleMakeMain(now time.Time) error {
	rows, err := actions.Of(d.db, actions.KindMakeMain, actions.Running)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if now.Sub(time.Unix(row.StartedAt, 0)) < makeMainWait {
			continue
		}
		said := d.nodeLabel(row.Subject) + " did not take over as the main computer, so this one stays it."
		if _, err := actions.End(d.db, row.ID, actions.Failed, said, now.Unix()); err != nil {
			return err
		}
		d.nodesChanged()
	}
	return nil
}
