package housekeeping

// Which processes make one thing, whose it is, and what is never touched.

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/scheduler/procload"
)

// owners is the agents a tree is: the one its members name, none when they name several, another home's agent is among them or none
// is named. A simulator runs under launchd with no environment of its agent's, and is every agent's that may have booted it.
func (o *Orphans) owners(members []procload.Proc) (agents []string, simulator bool, err error) {
	simulator = program(members[0]) == "launchd_sim"
	if simulator && o.SimulatorAgents != nil {
		agents, err = o.SimulatorAgents(members[0].Start)
		return agents, true, err
	}
	for _, p := range members {
		if p.Agent == "" || slices.Contains(agents, p.Agent) {
			continue
		}
		// A name no database here turned into a key (a runner has none) cannot be set against the sessions, which are by key.
		if !p.Mine || len(agents) > 0 || actor.KindOf(p.Agent) != actor.Agent {
			return nil, simulator, nil
		}
		agents = []string{p.Agent}
	}
	return agents, simulator, nil
}

// trees is the processes under each top of what agents started: from a process an agent owns, up through those owned and the shells
// whose environment cannot be read, then everything under that top but what is never touched.
func (o *Orphans) trees(procs []procload.Proc) [][]procload.Proc {
	byPID := make(map[int]procload.Proc, len(procs))
	children := map[int][]procload.Proc{}
	for _, p := range procs {
		byPID[p.PID] = p
		children[p.PPID] = append(children[p.PPID], p)
	}
	var tops []int
	topped := map[int]bool{}
	for _, p := range procs {
		if p.Agent == "" || o.untouched(p, byPID) {
			continue
		}
		for depth := 0; depth < 64; depth++ {
			up, ok := byPID[p.PPID]
			if !ok || up.PID == p.PID || o.untouched(up, byPID) || up.Agent == "" && !hiddenScript(up) {
				break
			}
			p = up
		}
		if !topped[p.PID] {
			topped[p.PID] = true
			tops = append(tops, p.PID)
		}
	}
	var out [][]procload.Proc
	for _, top := range tops {
		members := []procload.Proc{byPID[top]}
		for i := 0; i < len(members) && i < len(procs); i++ {
			for _, c := range children[members[i].PID] {
				if c.PID != members[i].PID && !o.untouched(c, byPID) {
					members = append(members, c)
				}
			}
		}
		out = append(out, members)
	}
	return out
}

// untouched is what is never ended, nor anything above it through it: init, the daemon and what started it, Handline's own, the app,
// tmux, the shared adb server, and the Simulator app a person looks at.
func (o *Orphans) untouched(p procload.Proc, byPID map[int]procload.Proc) bool {
	if p.PID <= 1 || p.PID == o.Self || p.PID == byPID[o.Self].PPID || p.Own {
		return true
	}
	// hl sim's driver carries the agent's environment and is Handline's own, as is what it runs: the sweep of devices ends it.
	for up, depth := p, 0; up.PID > 1 && depth < 64; up, depth = byPID[up.PPID], depth+1 {
		if strings.Contains(up.Cmd, " sim _serve ") {
			return true
		}
	}
	exe := p.Executable()
	switch name := program(p); {
	case name == "adb", name == "tmux", strings.HasPrefix(name, "tmux:"), name == "ssh-agent", name == "gpg-agent":
		return true
	}
	return o.App != "" && strings.HasPrefix(exe, o.App+"/") || strings.Contains(exe, "/Simulator.app/")
}

// program is the name of the program a process runs.
func program(p procload.Proc) string { return filepath.Base(p.Executable()) }

// hiddenScript is a shell running a command or a script whose environment cannot be read; a person's own shell, a login or a bare
// one, is not.
func hiddenScript(p procload.Proc) bool {
	if !p.Hidden || strings.HasPrefix(p.Cmd, "-") || len(strings.Fields(p.Cmd)) < 2 {
		return false
	}
	switch program(p) {
	case "sh", "bash", "zsh", "dash":
		return true
	}
	return false
}
