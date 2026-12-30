package reads

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/pause"
	"github.com/handline/handline/go/scheduler/sysres"
)

func (e *Env) status(c *rpc.Conn, params map[string]any) (any, error) { return e.Status(c.Server()) }

// Status is daemon.status as srv serves it: what status.changed carries.
func (e *Env) Status(srv *rpc.Server) (map[string]any, error) {
	st, _, err := e.StatusHealth(srv)
	return st, err
}

// StatusHealth is Status, and the health in it.
func (e *Env) StatusHealth(srv *rpc.Server) (map[string]any, Health, error) {
	stored, err := e.storedViews()
	if err != nil {
		return nil, Health{}, err
	}
	names := e.listAgents()
	byState := map[string]int{}
	for _, n := range names {
		state := noView
		if v, ok := stored[n]; ok {
			var view struct {
				State string `json:"state"`
			}
			if json.Unmarshal(v, &view) == nil && view.State != "" {
				state = view.State
			}
		}
		byState[state]++
	}
	items, err := e.founderItems()
	if err != nil {
		return nil, Health{}, err
	}
	weeks := e.VendorWeeks(time.Now().Unix())
	out := map[string]any{
		"alive": true, "version": srv.Sha, "exe": srv.Exe, "protocol": rpc.Protocol, "schema": srv.Schema,
		"started_at": ts(e.Started.Unix()),
		// This daemon drives no terminal host yet.
		"terminal_host": map[string]any{"name": "none", "health": "down", "detail": "this daemon does not drive a terminal host yet"},
		"agents":        map[string]any{"total": len(names), "by_state": byState},
		"inbox":         map[string]any{"unread": len(items)},
		"resources":     e.resources(),
		"paused":        e.paused(),
		"starts_held":   e.startsHeld(),
		"machine":       e.machine(),
		"keep_awake":    e.KeepAwakeView(),
		"weeks":         weeks,
	}
	if e.RelayPages != nil {
		out["relay_pages"] = e.RelayPages()
	}
	if e.Claude != "" { // as missing_tools: a daemon that runs no agent side has no vendor to pick
		vendors := e.vendors()
		missing := e.missingTools(vendors)
		e.withInstalls(vendors, missing)
		out["vendors"] = vendors
		if e.hasGitHubRemote() {
			out["github_remote"] = true
		}
		if len(missing) > 0 {
			out["missing_tools"] = missing
		}
	}
	// The machine's own needs-you items, none of an agent's: a low disk, slowness.
	if needs := e.machineNeeds(); len(needs) > 0 {
		out["needs_you"] = needs
	}
	h, err := e.Health()
	if err != nil {
		return nil, Health{}, err
	}
	out["health"] = h.view()
	return out, h, nil
}

// paused is DaemonStatus.paused: the founder's pause of new work, nil when there is none.
func (e *Env) paused() any {
	p, err := pause.Get(e.DB, time.Now())
	if err != nil || p == nil {
		return nil
	}
	var until any
	if p.Until != 0 {
		until = ts(p.Until)
	}
	return map[string]any{"since": ts(p.Since), "until": until, "machine": e.machine()}
}

// startsHeld is DaemonStatus.starts_held: why no new work starts anywhere (pause.StartsHeld), nil when it can.
func (e *Env) startsHeld() any {
	switch pause.StartsHeld(e.DB, time.Now()).First().Kind {
	case hold.Paused:
		return "hold"
	case hold.NoDeviceOn:
		return "no_device_on"
	}
	return nil
}

// machine is DaemonStatus.machine: the machine this daemon runs on, by its node id.
func (e *Env) machine() map[string]any {
	return map[string]any{"id": joined.NodeIDOf(e.Home), "name": sysres.MachineName()}
}

// deviceName is this machine's name as Settings > Devices shows it.
func (e *Env) deviceName() string { return sysres.OwnName(e.DB, e.Home) }

// machineNeeds are the items daemon.status carries: what the machine needs of the founder, oldest first.
func (e *Env) machineNeeds() []any {
	var out []any
	if since, free, ok := housekeeping.DiskNeed(e.DB); ok {
		out = append(out, map[string]any{"kind": "disk", "since": ts(since), "text": housekeeping.DiskNeedText(e.deviceName(), free)})
	}
	if s, ok := e.slowSpell(); ok {
		out = append(out, e.slowNeed(s))
	}
	return out
}

// resources is the latest measure for daemon.status: null until the process tracker has sampled, or on a daemon that does not.
func (e *Env) resources() map[string]any {
	if e.Resources == nil {
		return nil
	}
	r := e.Resources()
	if r == nil {
		return nil
	}
	// Whether this machine holds new starts at its CPU limit now, and why: placement's own answer.
	var hold any
	if e.MachineBusy != nil {
		if why := e.MachineBusy(); why != "" {
			hold = why
		}
	}
	r["start_hold"] = hold
	return r
}

// KeepAwakeView is DaemonStatus.keep_awake: the mode config.yaml sets, whether the sleep lock is held now, and since when while it is.
func (e *Env) KeepAwakeView() map[string]any {
	out := map[string]any{"mode": config.KeepAwake.Of(e.Home), "held": false}
	if e.KeepAwake != nil {
		if held, since := e.KeepAwake(); held {
			out["held"], out["since"] = true, ts(since.Unix())
		}
	}
	return out
}
