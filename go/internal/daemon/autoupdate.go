package daemon

// The master's own Auto update: its Mac app installs the cluster's newest release once no window is open there. Every other machine
// follows the master's release by itself, once no agent turn runs there (nodes.Registry.offer and appUpdate).

import (
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/reads"
)

const (
	// autoUpdateEvery spaces the installs the master's app makes by itself, which its app refuses while a window is open.
	autoUpdateEvery = time.Minute
	// stepEvery is how often the Auto update is looked at and a lent machine's Up turning told.
	stepEvery = 5 * time.Second
)

// updates is the master's Auto update: the last install asked of this Mac's app.
type updates struct {
	mu       sync.Mutex
	autoTry  time.Time
	autoWhat string
	autoBusy bool // an Auto ask waits for the app's answer
}

// clusterNewest is the newest release in the cluster: this build's, the one this Mac's app's channel has, and each online lent Mac's
// app's, pre-releases left out; "" when this build is no release.
func (d *Daemon) clusterNewest() string {
	newest := nodes.Release(d.nodes.Version)
	if newest == "" {
		return ""
	}
	for _, v := range append(d.nodes.AppVersions(), d.app.readyVersion()) {
		if !strings.Contains(nodes.Release(v), "-") && nodes.Newer(v, newest) {
			newest = nodes.Release(v)
		}
	}
	return newest
}

// newestVersion is the cluster's newest release when newer than this build, "" otherwise: what the master's own Update installs.
func (d *Daemon) newestVersion() string {
	if v := d.clusterNewest(); nodes.Newer(v, d.nodes.Version) {
		return v
	}
	return ""
}

// stepLoop looks at the Auto update, and tells a lent machine's Up turning (checkUp), every stepEvery until stop.
func (d *Daemon) stepLoop() {
	defer d.wg.Done()
	every := d.cfg.UpdateEvery
	if every <= 0 {
		every = stepEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	var lastNodeBeat time.Time
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		d.autoUpdate(time.Now())
		d.checkUp()
		lastNodeBeat = d.ownNodeBeat(time.Now(), lastNodeBeat)
	}
}

func (d *Daemon) ownNodeBeat(now, last time.Time) time.Time {
	if now.Sub(last) < time.Minute || d.nodes == nil {
		return last
	}
	if others, err := reads.OtherNodes(d.db, d.nodes.Self); err == nil && others {
		if err := keepOwnNode(d.db, d.cfg.Home); err != nil {
			d.cfg.Log("  node heartbeat: %v", err)
		}
	}
	return time.Now()
}

// autoUpdate keeps the master's own app current: with a newer release in the cluster, its app installs it once no window is open
// there, asked at most once each autoUpdateEvery and one ask at a time, off the step's own goroutine; the other machines follow as they
// do the master's build. It returns once the ask is answered.
func (d *Daemon) autoUpdate(now time.Time) <-chan struct{} {
	done := make(chan struct{})
	to := d.newestVersion()
	if to == "" {
		close(done)
		return done
	}
	d.upd.mu.Lock()
	if d.upd.autoBusy || to == d.upd.autoWhat && now.Sub(d.upd.autoTry) < autoUpdateEvery {
		d.upd.mu.Unlock()
		close(done)
		return done
	}
	d.upd.autoTry, d.upd.autoWhat, d.upd.autoBusy = now, to, true
	d.upd.mu.Unlock()
	go func() {
		defer close(done)
		_ = d.app.installIdle(to) // refused while a window is open there: asked again later
		d.upd.mu.Lock()
		d.upd.autoBusy = false
		d.upd.mu.Unlock()
	}()
	return done
}
