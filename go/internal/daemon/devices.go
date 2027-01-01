package daemon

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/protocol/devices"
)

// A session's end keeps the simulators and emulators its agent booted, as a restart's next session takes them up. devicesGraceS is how
// long a closed session keeps them: past it the agent is stopped, and they shut down, unless a person watches one.
const (
	devicesGraceS = 600
	devicesEvery  = time.Minute
)

func (d *Daemon) devicesLoop() {
	defer d.wg.Done()
	t := time.NewTicker(devicesEvery)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		d.reportOwnCLIs()
		sweepDevices(d.db, &sim.Env{Home: d.cfg.Home}, d.screens, time.Now().Unix(), d.stop)
		sweepWindows(d.db, d.screens)
		if d.cleaner != nil {
			if err := d.cleaner.Check(time.Now().Unix()); err != nil {
				d.cfg.Log("orphans: %v", err)
			}
		}
		if d.dev != nil {
			if err := (dbpkg.DeviceStore{DB: d.db}).PruneRemovals(time.Now().Add(-devices.RemovalRetention).Unix()); err != nil {
				d.cfg.Log("devices: could not prune removals: %v", err)
			}
			if err := (dbpkg.DeviceStore{DB: d.db}).PruneRemovedDoors(time.Now().Add(-time.Hour).Unix()); err != nil {
				d.cfg.Log("devices: could not prune removed doors: %v", err)
			}
		}
	}
}

// windowScreens is the screen hub's part that names the window each agent captured.
type windowScreens interface {
	Windows() []string
	Closed(agent, source string)
}

// sweepWindows lets go of the window each agent captured once its session has closed: the window is its while the session runs.
func sweepWindows(db *sql.DB, screens windowScreens) {
	for _, agent := range screens.Windows() {
		var closed sql.NullInt64
		err := db.QueryRowContext(context.Background(), "SELECT closed_at FROM agent_state WHERE agent = ?", agent).Scan(&closed)
		if errors.Is(err, sql.ErrNoRows) || err == nil && closed.Int64 != 0 {
			screens.Closed(agent, screenpipe.Window)
		}
	}
}

// deviceScreens is the screen hub's part a device's end reads and tells (screenpipe.Hub).
type deviceScreens interface {
	Watched(agent, source string) bool
	Closed(agent, source string)
}

// sweepDevices shuts down the devices of every agent that is gone (retired) or whose session closed more than devicesGraceS before now,
// except one a person watches: it stays its agent's, and goes on a later sweep once nobody does.
func sweepDevices(db *sql.DB, e *sim.Env, screens deviceScreens, now int64, stop <-chan struct{}) {
	seen := map[string]bool{}
	for _, b := range e.All() {
		if seen[b.Agent] {
			continue
		}
		seen[b.Agent] = true
		select {
		case <-stop:
			return
		default:
		}
		var closed sql.NullInt64
		err := db.QueryRowContext(context.Background(), "SELECT closed_at FROM agent_state WHERE agent = ?", b.Agent).Scan(&closed)
		gone := errors.Is(err, sql.ErrNoRows)
		if !gone && (err != nil || closed.Int64 == 0 || closed.Int64 > now-devicesGraceS) {
			continue
		}
		e.Reap(b.Agent, func(b *sim.Booted) bool { return screens.Watched(b.Agent, sim.Source) })
		if !slices.ContainsFunc(e.All(), func(o *sim.Booted) bool { return o.Agent == b.Agent }) {
			screens.Closed(b.Agent, sim.Source)
		}
	}
}
