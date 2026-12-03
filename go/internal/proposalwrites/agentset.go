package proposalwrites

import (
	"fmt"
	"maps"
	"slices"

	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// agentSetMethod is agent.set: the founder changes any setting of any agent, an agent any that widens no agent's power (setting.set's rule).
func (e *Env) agentSetMethod(c *rpc.Conn, params map[string]any) (any, error) {
	if r := c.Caller.Role; r != "agent" && r != "owner" { // the gate lets a paired device through at agent; the contract closes this method to it
		return nil, rpc.Refused("agent.set is for an agent on itself or the founder; this caller is "+r, "role", "")
	}
	bad := func(message, field string) error { return rpc.BadRequestError(message, field, rpc.InvalidParams) }
	agent, _ := params["agent"].(string)
	if agent == "" {
		return nil, bad("agent is an agent's name", "agent")
	}
	if !slices.Contains(paths.ListAgents(e.Home), agent) {
		err := rpc.NotFoundError("no such agent: " + agent)
		err.Data = map[string]any{"what": "agent", "name": agent}
		return nil, err
	}
	raw, isMap := params["values"].(map[string]any)
	if !isMap || len(raw) == 0 {
		return nil, bad("values is the settings to change, key to text", "values")
	}
	values := make(map[string]string, len(raw))
	for k, v := range raw {
		s, isText := v.(string)
		if !isText {
			return nil, bad(k+" is text, as `hl propose settings` writes it", "values")
		}
		values[k] = s
	}
	if c.Caller.Role == "agent" {
		comment := params["comment"]
		for _, k := range slices.Sorted(maps.Keys(values)) {
			if err := e.agentFieldOK(c, agent, k, values[k], comment); err != nil {
				return nil, err
			}
		}
	}
	return e.agentWrite(c, agent, values)
}

// agentFieldOK refuses an agent's change of field k to text that widens an agent's power, as setting.set does; a field the registry
// does not list is the founder's.
func (e *Env) agentFieldOK(c *rpc.Conn, agent, k, text string, comment any) error {
	d, ok := settingsreg.Lookup(k)
	if !ok || d.Store() != "field" {
		return rpc.Refused(fmt.Sprintf("%s is not an agent's own setting: settings.list names them, and setting.set writes them", k), "founder", "")
	}
	cur, err := e.Settings.Current(d, settingsreg.Agent, agent)
	if err != nil {
		return err
	}
	return e.widenOK(c, d, cur, settingsreg.FieldValue(d, text), comment)
}
