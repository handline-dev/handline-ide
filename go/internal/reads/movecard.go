package reads

import (
	"strconv"
	"strings"
)

// moveCard is the facts a workspace move's card was made with (proposalwrites' moveFacts), nil for any other call.
func moveCard(p proposal) map[string]any {
	if !p.truthy("move.workspace") {
		return nil
	}
	agents := []any{}
	for _, a := range strings.Split(p.text("move.agents"), ",") {
		if a != "" {
			agents = append(agents, a)
		}
	}
	count := func(k string) int { n, _ := strconv.Atoi(p.text(k)); return n }
	return map[string]any{"workspace": p.text("move.workspace"), "from": p.text("move.from"), "to": p.text("move.to"), "agents": agents,
		"folders": count("move.folders"), "worktrees": count("move.worktrees")}
}

// reasonAndMove puts the reason an agent gave on v, and a move card's facts. A call's why is its label, the card's head, so its reason
// is the one the agent gave with the ask.
func reasonAndMove(p proposal, v map[string]any) {
	if p.text("kind") != "call" {
		if p.truthy("why") {
			v["reason"] = p.text("why")
		}
		return
	}
	if p.truthy("set.reason") {
		v["reason"] = p.text("set.reason")
	}
	if move := moveCard(p); move != nil {
		v["move"] = move
	}
}
