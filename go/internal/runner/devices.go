package runner

import (
	"slices"
	"time"

	"github.com/handline/handline/go/internal/sim"
)

// The simulators and emulators an agent booted here outlive its session, as a restart's next session takes them up: past devicesGrace
// with no session of its agent here, they shut down, as on the master, unless a person watches one.
const (
	devicesGrace = 600 * time.Second
	devicesEvery = time.Minute
)

func (r *Runner) devicesLoop() {
	defer r.wg.Done()
	t := time.NewTicker(devicesEvery)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		r.sweepDevices(&sim.Env{Home: r.cfg.Home}, time.Now())
		if r.cleaner != nil {
			if err := r.cleaner.Check(time.Now().Unix()); err != nil {
				r.cfg.Log("runner: orphans: %v", err)
			}
		}
	}
}

// sweepDevices shuts down the devices of each agent with no session here for devicesGrace, counted from when a sweep first saw it
// without one.
func (r *Runner) sweepDevices(e *sim.Env, now time.Time) {
	booted := e.All()
	done := map[string]bool{}
	for _, b := range booted {
		if done[b.Agent] {
			continue
		}
		done[b.Agent] = true
		r.mu.Lock()
		_, running := r.sessions[b.Agent]
		since, seen := r.sessionless[b.Agent]
		switch {
		case running:
			delete(r.sessionless, b.Agent)
		case !seen:
			r.sessionless[b.Agent] = now
		}
		r.mu.Unlock()
		if running || !seen || now.Sub(since) < devicesGrace {
			continue
		}
		e.Reap(b.Agent, func(b *sim.Booted) bool { return r.screens.Watched(b.Agent, sim.Source) })
	}
	left := e.All()
	r.mu.Lock()
	for agent := range r.sessionless {
		if !slices.ContainsFunc(left, func(b *sim.Booted) bool { return b.Agent == agent }) {
			delete(r.sessionless, agent)
		}
	}
	r.mu.Unlock()
}
