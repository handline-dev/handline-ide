package compose

import (
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
)

// heldOn is AgentView.held_on: the other machine the agent's session is on, and since when it is silent; nil on this machine.
func (p *Parts) heldOn(reg *nodes.Registry, agent string) any {
	if reg == nil {
		return nil
	}
	handle, err := db.Terminal(p.db, agent)
	node, _, onRunner := term.OnRunner(handle)
	if err != nil || !onRunner {
		return nil
	}
	since, silent := reg.Silent(node)
	var at any
	if silent {
		at = since.Unix()
	}
	return map[string]any{"node": node, "machine": reg.NodeName(node), "silent_since": at}
}
