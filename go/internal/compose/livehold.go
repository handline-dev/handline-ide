package compose

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/hold"
)

// liveHold is the typed condition that holds agent now, for the cause of a task's wait: the offline device its session or its next start
// is on, then what holds its start (Lifecycle.Holds), then the usage limit it waits at (Mover.LimitHeld). The pause is left out: it holds
// new starts only, and hides nothing from a task in hand. A read that fails holds nothing: the next tick asks again.
func (p *Parts) liveHold(cfg Config, agent string) hold.Reason {
	row, err := db.GetAgentState(p.db, agent)
	if err != nil {
		cfg.Log("  %s: what holds it was not read: %v", agent, err)
		return hold.Reason{}
	}
	list, err := p.LC.Holds(p.db, agent, row)
	if err != nil {
		cfg.Log("  %s: what holds it was not read: %v", agent, err)
		return hold.Reason{}
	}
	first := list.Without(hold.Paused).First()
	if cfg.Nodes != nil {
		if node, offline := cfg.Nodes.Offline(agent); offline {
			held := hold.Reason{Kind: hold.DeviceOffline, Device: node, Name: cfg.Nodes.NodeName(node), Cause: "it is offline"}
			if state := cfg.Nodes.State(node); state.Away(cfg.Nodes.Now()) && !state.Since.IsZero() {
				held.Since = state.Since.Unix()
			}
			return held
		}
	}
	if first.OnMachine() || first.IsBusy() || p.LC.Mover == nil {
		return first
	}
	wait, err := p.LC.Mover.LimitHeld(agent, row)
	if err != nil {
		cfg.Log("  %s: its wait at a usage limit was not read: %v", agent, err)
		return first
	}
	if wait == nil {
		return first
	}
	return hold.Reason{Kind: hold.UsageWall, Account: wait.Account, Until: wait.Until, Cause: wait.Text}
}
