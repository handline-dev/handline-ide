package runner

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/agentload"
	"github.com/handline/handline/go/scheduler/procload"
)

// boot is a simulator an agent's command booted here, kept as the main computer keeps its own (simulator_runs).
type boot struct {
	Agent string `json:"agent"`
	Ended int64  `json:"ended"`
}

func bootsFile(home string) string { return filepath.Join(home, "runner-simulators.json") }

// boots is the simulator boots kept here; none before the first.
func (r *Runner) boots() ([]boot, error) {
	data, err := os.ReadFile(bootsFile(r.cfg.Home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var boots []boot
	return boots, json.Unmarshal(data, &boots)
}

// noteStarts keeps a simulator an agent's command booted.
func (r *Runner) noteStarts(agent string, data map[string]any, at int64) {
	booted := data[hooks.Simulator] == true
	if !booted {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var err error
	if booted {
		boots, readErr := r.boots()
		kept := slices.DeleteFunc(boots, func(b boot) bool { return b.Ended < at-int64(policy.SimulatorKeep/time.Second) })
		if !slices.Contains(kept, boot{agent, at}) { // a hook the link dropped is sent again
			kept = append(kept, boot{agent, at})
		}
		data, marshalErr := json.Marshal(kept)
		err = errors.Join(err, readErr, marshalErr, atomicfile.Write(bootsFile(r.cfg.Home), string(data)))
	}
	if err != nil {
		r.cfg.Log("runner: %s: its start was not kept: %v", agent, err)
	}
}

// simulatorAgents is every agent that may have booted the simulator that began at start.
func (r *Runner) simulatorAgents(start int64) ([]string, error) {
	r.mu.Lock()
	boots, err := r.boots()
	r.mu.Unlock()
	var agents []string
	for _, b := range boots {
		if after := b.Ended - start; after >= -5 && after <= agentload.SimulatorNear && !slices.Contains(agents, b.Agent) {
			agents = append(agents, b.Agent)
		}
	}
	return agents, err
}

// simulatorOf is one of them, for the process tracker, which counts the simulator to it.
func (r *Runner) simulatorOf(start int64) string {
	agents, err := r.simulatorAgents(start)
	if err != nil {
		r.cfg.Log("runner: whose the simulator is: %v", err)
	}
	if len(agents) == 0 {
		return ""
	}
	return agents[0]
}

// sessionsHere is the agents with a session on this machine.
func (r *Runner) sessionsHere() (map[string]housekeeping.Here, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make(map[string]housekeeping.Here, len(r.sessions))
	for agent, s := range r.sessions {
		var began int64
		if age := r.conversations[agent]; r.link != nil && s.Launch != "" && age.launch == s.Launch {
			began = age.began
		}
		out[agent] = housekeeping.Here{Began: began}
	}
	return out, nil
}

type conversationAge struct {
	launch string
	began  int64
}

func (r *Runner) keepConversations(link *rpc.Link, value any, sentAt int64) {
	ages := map[string]conversationAge{}
	if rows, ok := value.(map[string]any); ok {
		for agent, raw := range rows {
			row, _ := raw.(map[string]any)
			launch, _ := row["launch"].(string)
			age, ok := rpc.AsInt(row["age_s"])
			if ok && launch != "" && age >= 0 && age < sentAt {
				ages[agent] = conversationAge{launch: launch, began: sentAt - age}
			}
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.link == link {
		r.conversations = ages
	}
}

func launchFromEnv(value any) string {
	for _, entry := range homefiles.Strings(value) {
		if launch, ok := strings.CutPrefix(entry, "HANDLINE_LAUNCH="); ok {
			return launch
		}
	}
	return ""
}

// keepShown keeps the ports open in a web tab as the main computer's answer to a heartbeat said them; an answer with none (a main
// computer just started, or an older one) leaves them unknown.
func (r *Runner) keepShown(said any) {
	list, known := said.([]any)
	var ports []int
	for _, value := range list {
		if port, ok := rpc.AsInt(value); ok {
			ports = append(ports, int(port))
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.shown, r.shownKnown = ports, known
}

func (r *Runner) shownPorts() ([]int, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.shown, r.shownKnown
}

// orphans is the cleaner of what agents left running on this machine, as on the main computer; nil for a home that is not this
// user's own. A runner keeps no pinned folders: they are the main computer's.
func (r *Runner) orphans() *housekeeping.Orphans {
	if !paths.IsLive(r.cfg.Home) {
		return nil
	}
	o := &housekeeping.Orphans{
		Log: func(s string) { r.cfg.Log("runner: %s", s) }, Self: os.Getpid(), App: procload.AppBundle(), Done: r.stop,
		Processes:       r.procs.Processes,
		Sessions:        r.sessionsHere,
		SimulatorAgents: r.simulatorAgents,
		Listening:       r.procs.Listeners,
		Shown:           r.shownPorts,
		Watched: func(agent string) bool {
			return r.screens.Watched(agent, sim.Source) || (&sim.Env{Home: r.cfg.Home}).Held(agent)
		},
		Holds:  (&sim.Env{Home: r.cfg.Home}).Holds,
		Pinned: func() ([]string, error) { return nil, nil },
	}
	o.End = housekeeping.ListOnly(func(t housekeeping.Thing) error {
		top := t.Procs[0]
		r.cfg.Log("runner: orphans: would stop %d (%s, %d processes, %d MB): %s", top.PID, t.Agent, len(t.Procs), t.Memory()>>20, top.Cmd)
		return nil
	})
	return o
}

// stopRunning is the main computer's runner.running.stop: a person stops things that run here.
func (r *Runner) stopRunning(p map[string]any) (any, error) {
	if r.cleaner == nil {
		return nil, rpc.Refused("no list of what runs is kept where this runner is", "state", "")
	}
	results, err := r.cleaner.Stop(homefiles.Strings(p["ids"]), time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return map[string]any{"results": results}, nil
}
