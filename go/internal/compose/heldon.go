package compose

import (
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
)

// heldOn is AgentView.held_on: the other machine the agent's session is on, and since when it was last heard once it is away
// (State.Away); nil on this machine.
func (p *Parts) heldOn(reg *nodes.Registry, agent string) any {
	if reg == nil {
		return nil
	}
	handle, err := db.Terminal(p.db, agent)
	node, _, onRunner := term.OnRunner(handle)
	if err != nil || !onRunner {
		return nil
	}
	var at any
	if st := reg.State(node); st.Away(reg.Now()) {
		at = st.Since.Unix()
	}
	return map[string]any{"node": node, "machine": reg.NodeName(node), "silent_since": at}
}
