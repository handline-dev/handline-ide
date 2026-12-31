package nodes

import (
	"errors"
	"slices"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

// ServersOf is the servers agent's processes listen on where its session is on a runner, from that runner's newest heartbeat; none for
// a session here, or on a runner offline.
func (r *Registry) ServersOf(agent string) []procload.Server {
	node, err := r.SessionNode(agent)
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

// ServerAgents is each agent the runner node's newest heartbeat lists a server on port for; none when it lists none, or was not heard.
func (r *Registry) ServerAgents(node string, port int) []string {
	b, _, _ := r.Heard(node)
	var out []string
	for _, s := range b.Sessions {
		if slices.ContainsFunc(s.Servers, func(srv procload.Server) bool { return srv.Port == port }) {
			out = append(out, s.Agent)
		}
	}
	return out
}

// StopServer has the runner on node end agent's server on port (runner.server.stop) and says how many processes it ended:
// procload.ErrNoServer when the runner lists none, ErrOffline when it cannot be reached.
func (r *Registry) StopServer(node, agent string, port int) (int, error) {
	if !r.State(node).Up {
		return 0, ErrOffline
	}
	got, err := r.Call(node, "runner.server.stop", map[string]any{"agent": agent, "port": port})
	var refusal *rpc.Error
	if errors.As(err, &refusal) && refusal.Code == "not_found" {
		return 0, procload.ErrNoServer
	}
	if err != nil {
		return 0, err
	}
	if n, ok := rpc.AsInt(got["stopped"]); ok {
		return int(n), nil
	}
	n, _ := got["stopped"].(float64)
	return int(n), nil
}

// ErrOffline is a machine that cannot be reached now.
var ErrOffline = errors.New("the machine the agent's session is on is offline")

// SessionEnded is whether the runner node's newest heartbeat says the session in pane handle has ended: nothing runs in it any more. Only a
// heartbeat heard after since counts: an older one may be about the launch before the one that was typed into the pane since.
func (r *Registry) SessionEnded(node, handle string, since time.Time) bool {
	b, at, ok := r.Heard(node)
	if !ok || !at.After(since) {
		return false
	}
	return slices.ContainsFunc(b.Sessions, func(s runner.BeatSession) bool { return s.Handle == handle && s.Ended })
}
