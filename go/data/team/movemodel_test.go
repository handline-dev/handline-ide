package team

import (
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

// A move to another tool starts on the model of the same tier there, the last when it has fewer, with the agent's effort when that model
// takes it: Claude Code's tiers by family (its list is in menu order), another tool's in its own order.
func TestMoveModelTakesTheSameTierInTheOtherTool(t *testing.T) {
	models := map[string][]agent.Model{
		"claude": {{ID: "claude-opus-5-5", Family: "opus", Short: true, Efforts: []string{"high", "max"}}, {ID: "claude-opus-5", Family: "opus"},
			{ID: "claude-sonnet-5-5", Family: "sonnet", Short: true}, {ID: "claude-fable-5-2", Family: "fable", Short: true},
			{ID: "claude-haiku-5-5", Family: "haiku", Short: true}},
		"codex": {{ID: "gpt-6.3-astra", Family: "astra", Short: true}, {ID: "gpt-6.2-astra", Family: "astra"},
			{ID: "gpt-6.2-sol", Family: "sol", Short: true, Efforts: []string{"low", "high"}, DefaultEffort: "low"},
			{ID: "gpt-6.1-terra", Family: "terra", Short: true, Efforts: []string{"low"}, DefaultEffort: "low"},
			{ID: "gpt-6-luna", Family: "luna", Short: true, DefaultEffort: "medium"}},
	}
	for _, c := range []struct{ from, effort, model, wantEffort string }{
		{"claude-opus-5-5", "high", "gpt-6.2-sol", "high"}, {"claude-opus-5", "max", "gpt-6.2-sol", "low"},
		{"claude-sonnet-5-5", "high", "gpt-6.1-terra", "low"}, {"claude-haiku-5-5", "low", "gpt-6-luna", "medium"},
		{"claude-fable-5-2", "low", "gpt-6.3-astra", ""},
	} {
		if m, effort, ok := MoveModel(models, "claude", c.from, c.effort, "codex"); !ok || m.ID != c.model || effort != c.wantEffort {
			t.Errorf("%s %s: %v %s %s", c.from, c.effort, ok, m.ID, effort)
		}
	}
	if m, _, ok := MoveModel(models, "codex", "gpt-6.2-sol", "low", "claude"); !ok || m.ID != "claude-opus-5-5" {
		t.Errorf("back: %v %s", ok, m.ID)
	}
	if _, _, ok := MoveModel(models, "claude", "claude-opus-5-5", "high", "none"); ok {
		t.Error("a tool with no models gave one")
	}
}
