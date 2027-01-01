package procload

import (
	"time"

	"github.com/handline/handline/go/scheduler/sysres"
)

// latest is the newest sample; ok false before the first. Call with t.mu held.
func (t *Tracker) latest() (sample, bool) {
	if len(t.ring) == 0 {
		return sample{}, false
	}
	return t.ring[len(t.ring)-1], true
}

// LatestMachine is the machine at the latest sample, for the load gate and placement; nil before the first.
func (t *Tracker) LatestMachine() *sysres.Machine {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.latest()
	if !ok {
		return nil
	}
	m := s.Machine
	return &m
}

// Busy is the CPU every process used at the latest sample (the load list's This Mac total) and the agents' part of it, in percent of the
// whole machine; ok false before the second, as the first has no interval to measure CPU over.
func (t *Tracker) Busy() (all, agents float64, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.ring) < 2 {
		return 0, 0, false
	}
	s := t.ring[len(t.ring)-1]
	if s.Machine.Cores <= 0 {
		return 0, 0, false
	}
	for name, u := range s.Agents {
		all += u.CPU
		if name != "" {
			agents += u.CPU
		}
	}
	cores := float64(s.Machine.Cores)
	return all / cores, agents / cores, true
}

// AgentsMemory is when the latest sample was taken and each agent's memory in bytes in it; 0 and nil before the first.
func (t *Tracker) AgentsMemory() (at int64, rss map[string]int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	s, ok := t.latest()
	if !ok {
		return 0, nil
	}
	rss = make(map[string]int64, len(s.Agents))
	for name, u := range s.Agents {
		if name != "" {
			rss[name] = u.RSS
		}
	}
	return s.At, rss
}

// Resources is the latest sample as daemon.status serves it: each agent's CPU (percent of one core) and memory, and the machine's disk;
// nil before the first.
func (t *Tracker) Resources() map[string]any {
	t.mu.Lock()
	s, ok := t.latest()
	t.mu.Unlock()
	if !ok {
		return nil
	}
	agents := map[string]any{}
	for name, u := range s.Agents {
		if name != "" {
			agents[name] = map[string]any{"cpu_pct": u.CPU, "rss_bytes": u.RSS}
		}
	}
	machine := map[string]any{"disk_free_bytes": s.Machine.DiskFree, "disk_total_bytes": s.Machine.DiskTotal}
	return map[string]any{"at": time.Unix(s.At, 0).UTC().Format(time.RFC3339), "agents": agents, "machine": machine}
}
