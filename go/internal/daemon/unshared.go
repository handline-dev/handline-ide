package daemon

import (
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// unsharedOn is node's sessions its Share no longer allows, as Node.unshared_sessions: the agent, the person it runs for, its task and
// since when. A read that fails shows none and is logged.
func (d *Daemon) unsharedOn(node string) []any {
	out := []any{}
	rows, err := d.nodes.UnsharedOn(node)
	if err != nil {
		d.cfg.Log("nodes: %s: unshared sessions not read: %v", node, err)
		return out
	}
	for _, u := range rows {
		var task any
		if u.Task != 0 {
			task = u.Task
		}
		out = append(out, map[string]any{"agent": u.Agent, "person": u.Person, "task": task, "since": u.Since})
	}
	return out
}

// stopSessions is node.sessions.stop: the machine's own person, or the main computer's owner for any machine, takes back sessions its
// Share no longer allows. Narrowing the Share stops nothing by itself; this is the call that does.
func (d *Daemon) stopSessions(c *rpc.Conn, p map[string]any) (any, error) {
	node, _ := p["node"].(string)
	raw, ok := p["agents"].([]any)
	if node == "" || !ok {
		return nil, rpc.BadRequestError("node is a machine's node id and agents the keys of its sessions to take back", "agents", rpc.InvalidParams)
	}
	agents := make([]string, 0, len(raw))
	for _, a := range raw {
		key, ok := a.(string)
		if !ok || key == "" {
			return nil, rpc.BadRequestError("agents are agent keys", "agents", rpc.InvalidParams)
		}
		agents = append(agents, key)
	}
	if node == d.nodes.Self {
		return nil, rpc.Refused("a session on the main computer's own machine is not taken back here", "node", "")
	}
	if c.Caller.Role != "owner" {
		own, err := d.nodes.PersonOfNode(node)
		if err != nil {
			return nil, err
		}
		if who := devices.PersonOf(c); own == "" || who != own {
			return nil, rpc.Refused("only the person whose machine it is, or the owner, takes sessions back from it", "person", "")
		}
	}
	got, err := d.nodes.StopUnshared(node, agents)
	if err != nil {
		return nil, err
	}
	taken := make([]string, 0, len(got))
	for _, g := range got {
		taken = append(taken, g.Agent)
	}
	return map[string]any{"taken": taken}, nil
}
