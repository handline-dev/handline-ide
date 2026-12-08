package nodes

import (
	"slices"

	"github.com/handline/handline/go/scheduler/procload"
)

// ServersOf is the servers agent's processes listen on where its session is on a runner, from that runner's newest heartbeat; none for
// a session here, or on a runner offline.
func (r *Registry) ServersOf(agent string) []procload.Server {
	node, err := r.sessionNode(agent)
	if err != nil || node == "" || node == r.Self || !r.State(node).Up {
		return nil
	}
	b, _, _ := r.Heard(node)
	for _, s := range b.Sessions {
		if s.Agent == agent {
			return slices.Clone(s.Servers)
		}
	}
	return nil
}
