package team

import (
	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/config"
)

// builtinModel is vendor's model when nothing sets one: sonnet for claude; "" for any other, which its CLI reads as its own default.
func builtinModel(vendor string) string {
	if vendor == DefaultVendor {
		return DefaultModel
	}
	return ""
}

// NewAgentDefaults is the model and effort a new agent of vendor gets when it is registered with none: home's config.yaml's, else the
// built-in ones.
func NewAgentDefaults(home, vendor string) (model, effort string) {
	m, ok := config.NewModel[vendor]
	if !ok {
		return builtinModel(vendor), DefaultEffort
	}
	cfg, _ := config.Load(home)
	return m.In(cfg), config.NewEffort[vendor].In(cfg)
}

// LaunchEffort is the effort a session of an agent with settings cfg, of tool vendor, starts with: its own, or EffortFor's when its model
// does not take that one (kept from before the tool's list was held, or a default).
func (r *Roster) LaunchEffort(vendor string, cfg Config) string {
	_, _, effort := Parts(cfg)
	model, _ := cfg["model"].(string)
	models := r.Models
	if models == nil {
		models = func() map[string][]agent.Model { return ToolModels(r.Home) }
	}
	if v, m, ok := ModelTool(models(), vendor, model); ok && v == vendor {
		return EffortFor(r.Home, v, m, effort)
	}
	return effort
}

// HeldOf is the kept rules agent's sessions start under (HeldFor), none for an agent that is not registered.
func (r *Roster) HeldOf(agent string) (Held, error) {
	if r.err != nil {
		return Held{}, r.err
	}
	at, err := find(r.DB, agent)
	if err != nil || at.ws == 0 {
		return Held{}, err
	}
	return HeldFor(r.DB, at.ws)
}
