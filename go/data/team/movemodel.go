package team

import (
	"slices"

	"github.com/handline/handline/go/agentctl/agent"
)

// MoveModel is the model of tool to, and its effort, that a move from model of tool own starts on: the one at the place in to's tiers
// that model has in own's (the last when to's are fewer, the first when model is not among own's), with effort kept when that model
// takes it, else its default. A tool with no models gives none.
func MoveModel(models map[string][]agent.Model, own, model, effort, to string) (agent.Model, string, bool) {
	theirs := tiers(to, models[to])
	if len(theirs) == 0 {
		return agent.Model{}, "", false
	}
	place := 0
	if _, m, ok := ModelTool(models, own, model); ok {
		place = max(0, slices.IndexFunc(tiers(own, models[own]), func(x agent.Model) bool { return x.Family == m.Family }))
	}
	pick := theirs[min(place, len(theirs)-1)]
	if slices.Contains(pick.Efforts, effort) {
		return pick, effort, true
	}
	return pick, pick.DefaultEffort, true
}

// tiers is a tool's short list (all its models when none is short), most capable first: Claude Code's by ClaudeFamilies, since its
// list is in its own menu order; any other tool's in its own order, which is by priority.
func tiers(vendor string, models []agent.Model) []agent.Model {
	var out []agent.Model
	for _, m := range models {
		if m.Short {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		out = slices.Clone(models)
	}
	if vendor == DefaultVendor {
		rank := func(m agent.Model) int {
			if i := slices.Index(ClaudeFamilies, m.Family); i >= 0 {
				return i
			}
			return len(ClaudeFamilies)
		}
		slices.SortStableFunc(out, func(a, b agent.Model) int { return rank(a) - rank(b) })
	}
	return out
}
