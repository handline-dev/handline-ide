package daemon

import (
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/settingsreg"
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
	return unsharedRows(rows)
}

// unsharedRows is rows as Node.unshared_sessions says them.
func unsharedRows(rows []nodes.Unshared) []any {
	out := []any{}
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
	if err := d.mayTakeBack(c, node); err != nil {
		return nil, err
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

// mayTakeBack is nil when c may take back or read the sessions of node: the machine's own person, or the main computer's owner for any.
func (d *Daemon) mayTakeBack(c *rpc.Conn, node string) error {
	if c.Caller.Role == "owner" {
		return nil
	}
	own, err := d.nodes.PersonOfNode(node)
	if err != nil {
		return err
	}
	if who := devices.PersonOf(c); own == "" || who != own {
		return rpc.Refused("only the person whose machine it is, or the owner, takes sessions back from it", "person", "")
	}
	return nil
}

// unsharedPreview is node.unshared_preview: the sessions on node that the Share named (share, and share_with under people) would no
// longer allow, read by the rule node.status unshared_sessions uses and changing nothing.
func (d *Daemon) unsharedPreview(c *rpc.Conn, p map[string]any) (any, error) {
	node, _ := p["node"].(string)
	mode, _ := p["share"].(string)
	if node == "" {
		return nil, rpc.BadRequestError("node is a machine's node id", "node", rpc.InvalidParams)
	}
	if mode != config.ShareOff && mode != config.ShareTeam && mode != config.SharePeople {
		return nil, rpc.BadRequestError("share is off, team or people", "share", rpc.InvalidParams)
	}
	var with []string
	if rawValue, present := p["share_with"]; present && rawValue != nil {
		raw, isList := rawValue.([]any)
		if !isList {
			return nil, rpc.BadRequestError("share_with is a list of person keys", "share_with", rpc.InvalidParams)
		}
		for _, w := range raw {
			key, ok := w.(string)
			if !ok || key == "" {
				return nil, rpc.BadRequestError("share_with is a list of person keys", "share_with", rpc.InvalidParams)
			}
			with = append(with, key)
		}
	}
	if err := d.mayTakeBack(c, node); err != nil {
		return nil, err
	}
	current, err := settingsreg.ShareOf(d.cfg.Home, d.db, node)
	if err != nil {
		return nil, err
	}
	rows, err := d.nodes.UnsharedUnder(node, nodes.Share{Mode: mode, With: with, Person: current.Person})
	if err != nil {
		return nil, err
	}
	return map[string]any{"sessions": unsharedRows(rows)}, nil
}
