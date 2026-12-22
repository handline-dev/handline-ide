package daemon

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// healthEvery is the cadence for status fields that may change between daemon writes.
const healthEvery = 5 * time.Second

// healthWatch keeps the values the status topic was last told. mu is held from the read to the append, so two tellers
// cannot leave an older status last.
type healthWatch struct {
	mu                sync.Mutex
	told              reads.Health
	awake             map[string]any
	weeks             []reads.VendorWeek
	relayPagesChanged chan struct{}
}

// healthLoop looks at health every healthEvery (Config.HealthEvery) until the daemon closes.
func (d *Daemon) healthLoop() {
	defer d.wg.Done()
	every := d.cfg.HealthEvery
	if every <= 0 {
		every = healthEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	relayPublishPending := false
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
			if relayPublishPending {
				relayPublishPending = !d.tell(true)
			} else {
				d.checkHealth()
			}
		case <-d.health.relayPagesChanged:
			relayPublishPending = !d.tell(true)
		}
	}
}

// checkHealth tells status.changed when a watched field changes. It reports whether it told.
func (d *Daemon) checkHealth() bool { return d.tell(false) }

// statusChanged tells the status topic daemon.status as it stands.
func (d *Daemon) statusChanged() { d.tell(true) }

// relayPagesChanged wakes the status publisher even if the grant returns to its previous value
// between reads. The publisher samples the current grant under the same lock as its other updates.
func (d *Daemon) relayPagesChanged() {
	select {
	case d.health.relayPagesChanged <- struct{}{}:
	default:
	}
}

// seedHealth keeps the starting values as told, so the first check tells only a change.
func (d *Daemon) seedHealth() {
	renv := d.readsEnv()
	d.health.mu.Lock()
	defer d.health.mu.Unlock()
	d.health.awake = renv.KeepAwakeView()
	d.health.relayPagesChanged = make(chan struct{}, 1)
	d.health.weeks = renv.VendorWeeks(time.Now().Unix())
	if h, err := renv.Health(); err == nil {
		d.health.told = h
	}
}

// tell publishes the current status if forced or a watched field changed, and keeps the published values.
func (d *Daemon) tell(always bool) bool {
	d.health.mu.Lock()
	defer d.health.mu.Unlock()
	renv := d.readsEnv()
	if !always {
		h, err := renv.Health()
		if err != nil || h.Level == d.health.told.Level && h.Text == d.health.told.Text && maps.Equal(renv.KeepAwakeView(), d.health.awake) &&
			slices.Equal(renv.VendorWeeks(time.Now().Unix()), d.health.weeks) {
			return false
		}
	}
	st, h, err := renv.StatusHealth(d.local)
	if err != nil {
		d.cfg.Log("  stream: status.changed: %v", err)
		return false
	}
	if _, err := d.hub.Append(stream.Entry{Topic: "status", Type: "status.changed", Data: st}); err != nil {
		d.cfg.Log("  stream: status.changed: %v", err)
		return false
	}
	d.health.told = h
	d.health.awake, _ = st["keep_awake"].(map[string]any)
	d.health.weeks, _ = st["weeks"].([]reads.VendorWeek)
	return true
}
