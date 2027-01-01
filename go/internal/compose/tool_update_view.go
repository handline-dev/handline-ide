package compose

import (
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
)

// toolUpdate is the old tool holding this agent, with the visible action and capability.
func (p *Parts) toolUpdate(cfg Config, agent string) any {
	placer, ok := placerOf(cfg)
	if !ok {
		return nil
	}
	why := placer.OldTool(agent)
	if !why.OldTool {
		return nil
	}
	device, err := db.DeviceOfNode(p.db, why.Device)
	if err != nil {
		cfg.Log("  agent view: %s: %v", agent, err)
		return nil
	}
	out := map[string]any{"reason": "cli_old", "node": why.Device, "device": device, "device_name": why.Name, "vendor": why.Vendor}
	if why.CanUpdate != nil {
		out["can_update"] = *why.CanUpdate
	}
	if action, found, err := actions.Last(p.db, actions.KindCLIUpdate, why.Device+":"+why.Vendor); err == nil && found {
		out["action"] = action.Listed()
	}
	return out
}
