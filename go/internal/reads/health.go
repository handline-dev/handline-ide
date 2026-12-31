package reads

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/scheduler/pause"
)

// The DaemonHealth levels.
const (
	healthOK   = "ok"
	healthHeld = "held"
)

// HealthClock keeps since when DaemonHealth has had its level, for every server of one daemon; nil reads as the daemon's start.
type HealthClock struct {
	mu    sync.Mutex
	level string
	since int64
}

// at is since when level has held, now being the read's time: a new level starts now.
func (h *HealthClock) at(level string, now, started int64) int64 {
	if h == nil {
		return started
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.level == "" {
		h.level, h.since = level, started
	}
	if h.level != level {
		h.level, h.since = level, now
	}
	return h.since
}

// Health is DaemonHealth; Since is unix seconds. Kind is what holds (a healthKind), Machine the node id of the machine a machine hold or a disk need is on.
type Health struct {
	Level, Text   string
	Since         int64
	Kind, Machine string
	// Count is the agents a machine or account hold keeps back, for kinds machine and account.
	Count int
}

// The DaemonHealth kinds: what a held level is about.
const (
	kindPause   = "pause"
	kindMachine = "machine"
	kindNeed    = "need"
	kindAccount = "account"
)

// Health is DaemonStatus.health as it stands: the daemon's health check reads it alone, and daemon.status with the rest.
func (e *Env) Health() (Health, error) {
	stored, err := e.storedViews()
	if err != nil {
		return Health{}, err
	}
	var in healthIn
	for _, n := range e.listAgents() {
		var view struct {
			Status struct{ Reason, Text string } `json:"status"`
		}
		if v, ok := stored[n]; ok && json.Unmarshal(v, &view) == nil {
			if _, waits := accountWait[view.Status.Reason]; waits {
				in.waiting = append(in.waiting, view.Status.Reason)
			}
			if cause := hold.BusyCause(view.Status.Text); (view.Status.Reason == status.Load || view.Status.Reason == status.DevicesBusy) && cause != "" {
				in.held = append(in.held, machineWait{cause, e.agentMachine(n)})
			}
		}
	}
	if p, _ := pause.Get(e.DB, time.Now()); p != nil {
		in.paused = pause.Reason(*p).Text()
	}
	for _, n := range e.machineNeeds() {
		in.needs = append(in.needs, e.needSaid(n.(map[string]any)))
	}
	h := healthOf(in)
	h.Since = e.HealthClock.at(h.Level, time.Now().Unix(), e.Started.Unix())
	return h, nil
}

// agentMachine is the node id of the machine agent's sessions open on, "" when no one says.
func (e *Env) agentMachine(agent string) string {
	if e.AgentMachine == nil {
		return ""
	}
	return e.AgentMachine(agent)
}

// needSaid is a needs_you item as health says it: a line that stays the same while the need does, so the topic is not told each time
// its figure moves, and the node id of the machine it is on.
func (e *Env) needSaid(n map[string]any) needSaid {
	if n["kind"] == "disk" {
		return needSaid{housekeeping.DiskNeedLine(e.deviceName()), joined.NodeIDOf(e.Home)}
	}
	t, _ := n["text"].(string)
	if n["kind"] == slowKind {
		return needSaid{t, joined.NodeIDOf(e.Home)}
	}
	return needSaid{line: t}
}

// accountWait is what an agent waits on, by its status reason, said without the status text's figures (until when), so the
// topic is not told each time they move.
var accountWait = map[string]string{
	status.Full: "no room to start",
	status.Wall: "a usage limit",
}

func (h Health) view() map[string]any {
	v := map[string]any{"level": h.Level, "text": h.Text, "since": ts(h.Since)}
	if h.Kind != "" {
		v["kind"] = h.Kind
	}
	if h.Machine != "" {
		v["machine"] = h.Machine
	}
	if h.Count > 0 {
		v["count"] = h.Count
	}
	return v
}

// machineWait is an agent whose start its machine's CPU limit holds now: the machine's own words and its node id.
type machineWait struct{ cause, machine string }

// needSaid is a need's health line and the node id of its machine, "" for none.
type needSaid struct{ line, machine string }

// healthIn is what DaemonHealth is made from: the pause's text ("" for none), the needs, and in name order the agents a CPU limit holds
// and the waiting agents' status reasons.
type healthIn struct {
	paused  string
	held    []machineWait
	needs   []needSaid
	waiting []string
}

// healthOf is DaemonHealth: held for the first cause that holds work back, else ok. A CPU limit holds only while it holds a start, and
// its line counts the agents it holds on the first one's machine.
func healthOf(in healthIn) Health {
	switch {
	case in.paused != "":
		return Health{Level: healthHeld, Text: in.paused, Kind: kindPause}
	case len(in.held) > 0:
		first, count := in.held[0], 0
		for _, w := range in.held {
			if w.machine == first.machine {
				count++
			}
		}
		return Health{Level: healthHeld, Text: agentsWait(count) + ": " + first.cause, Kind: kindMachine, Machine: first.machine, Count: count}
	case len(in.needs) > 0:
		return Health{Level: healthHeld, Text: in.needs[0].line, Kind: kindNeed, Machine: in.needs[0].machine}
	case len(in.waiting) > 0:
		return Health{Level: healthHeld, Text: agentsWait(len(in.waiting)) + " for an account: " + accountWait[in.waiting[0]], Kind: kindAccount, Count: len(in.waiting)}
	}
	return Health{Level: healthOK}
}

// agentsWait is "1 agent waits" or "n agents wait".
func agentsWait(n int) string {
	if n == 1 {
		return "1 agent waits"
	}
	return fmt.Sprintf("%d agents wait", n)
}
