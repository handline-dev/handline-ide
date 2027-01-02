package daemon

import (
	"os"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/agentload"
	"github.com/handline/handline/go/scheduler/procload"
)

// orphans is the cleaner of what agents left running on this machine; nil when the daemon does not watch the processes, and for a test
// daemon on a copy of the board, which knows the folders and not the sessions at work in them.
func (d *Daemon) orphans() *housekeeping.Orphans {
	if d.load == nil || !paths.IsLive(d.cfg.Home) {
		return nil
	}
	o := &housekeeping.Orphans{
		Log: func(s string) { d.cfg.Log("%s", s) }, Self: os.Getpid(), App: procload.AppBundle(), Done: d.stop,
		Processes:       d.load.Processes,
		Sessions:        d.sessionsHere,
		SimulatorAgents: func(start int64) ([]string, error) { return agentload.SimulatorsOf(d.db, start) },
		Listening:       d.load.Listeners,
		Shown:           d.webtabs.ShownPorts,
		Watched: func(agent string) bool {
			return d.screens.Watched(agent, sim.Source) || (&sim.Env{Home: d.cfg.Home}).Held(agent)
		},
		Holds:  (&sim.Env{Home: d.cfg.Home}).Holds,
		Pinned: func() ([]string, error) { return dbpkg.PinnedFolders(d.db) },
		Ended:  d.recordStoppedOrphan,
	}
	return o
}

// sessionsHere is the agents with a session on this machine: one the board holds open here, or a terminal pane.
func (d *Daemon) sessionsHere() (map[string]housekeeping.Here, error) {
	began, err := dbpkg.ConversationsBegan(d.db, d.nodes.Self, d.nodes.Self)
	if err != nil {
		return nil, err
	}
	open, err := dbpkg.OpenAgents(d.db, d.nodes.Self)
	if err != nil {
		return nil, err
	}
	out := map[string]housekeeping.Here{}
	for _, agent := range open {
		out[agent] = housekeeping.Here{Began: began[agent].Began}
	}
	for agent := range d.agentPanes() {
		out[agent] = housekeeping.Here{Began: began[agent].Began}
	}
	return out, nil
}

// recordStoppedOrphan records a tree the sweep ended.
func (d *Daemon) recordStoppedOrphan(t housekeeping.Thing) {
	memory, top := t.Memory(), t.Procs[0]
	command := top.Cmd
	d.cfg.Log("orphans: stopped %d (%s, %d processes, %d MB): %s", top.PID, t.Agent, len(t.Procs), memory>>20, command)
	_, err := dbpkg.AddEvent(d.db, t.Agent, "orphan_stopped", dbpkg.KV{K: "pid", V: top.PID}, dbpkg.KV{K: "processes", V: len(t.Procs)},
		dbpkg.KV{K: "memory", V: memory}, dbpkg.KV{K: "command", V: command})
	if err != nil {
		d.cfg.Log("orphans: stopped event not recorded: %v", err)
	}
}
