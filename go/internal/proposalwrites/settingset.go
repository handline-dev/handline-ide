package proposalwrites

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// setting.set is the one write of a setting at any scope, by the registry: an agent changes any value, except one change that widens an
// agent's power, which takes the founder's OK (a proposal, or a comment of theirs that orders it). reset puts the value back to its
// default at that scope.

func (e *Env) settingSetMethod(c *rpc.Conn, p map[string]any) (any, error) {
	bad := func(message, field string) error { return rpc.BadRequestError(message, field, rpc.InvalidParams) }
	key, _ := p["key"].(string)
	d, ok := settingsreg.Lookup(key)
	if !ok {
		e := rpc.BadRequestError(fmt.Sprintf("%q is not a setting: settings.list names them", key), "key", rpc.InvalidParams)
		e.Data["unknown"] = "setting" // a client on a newer build tells an older daemon by this, not by the words
		return nil, e
	}
	scope, name, err := settingsreg.ScopeParam(p)
	if err != nil {
		return nil, settingsreg.CallError(err)
	}
	if !d.Has(scope) {
		return nil, bad(fmt.Sprintf("%s is kept at %s, not at %s", key, strings.Join(d.Scopes, " and "), scope), scope)
	}
	if c.Caller.Role == "member" && d.Store() != "node" {
		return nil, rpc.Refused("a member sets only their own machine's on and cpu_limit_pct", "role", "")
	}
	reset := p["reset"] == true
	value, given := p["value"]
	switch {
	case reset && given:
		return nil, bad("give value or reset, not both", "value")
	case !reset && (!given || value == nil):
		return nil, bad("value is the setting's new value; reset puts back its default", "value")
	case reset && (d.Key == "cluster_name" || d.Key == "repo"):
		return nil, bad(key+" has no default to go back to", "reset")
	}
	if !reset && !d.KindOK(value) {
		return nil, bad(fmt.Sprintf("%s takes a %s value", key, d.Kind), "value")
	}
	if at := d.StoreAt(scope); !reset && slices.Contains([]string{"workspace", "node", "account"}, at) {
		if why := d.Bad(value); why != "" {
			return nil, bad(why, "value")
		}
	}
	if v, _ := value.(string); d.Store() == "env" && strings.ContainsRune(v, 0) {
		return nil, bad("a variable's value holds no NUL", "value") // exec refuses it, and every launch in its scope with it
	}
	src := e.Settings
	target, err := src.Target(scope, name)
	if err != nil {
		return nil, settingsreg.CallError(err)
	}
	cur, err := src.Current(d, scope, target)
	if err != nil {
		return nil, err
	}
	next := value
	if reset {
		next = cur.Default
	}
	if err := e.widenOK(c, d, cur, name, next, p["comment"]); err != nil {
		return nil, err
	}
	if d.Store() == "app" && cur.Value == nil {
		machine, _ := db.NodeName(e.DB, target, sysres.MachineName())
		return nil, rpc.Refused("no Mac app that picks its updates is open on "+cmp.Or(machine, target)+": only the master's picks a channel, the others run its version", "app", "")
	}
	if reset {
		value = nil
		if !cur.Differs {
			return c.Effect(func(*sql.Tx) (map[string]any, error) {
				return map[string]any{"accepted": true, "said": key + " is at its default already"}, nil
			})
		}
	}
	rid, _ := p["request_id"].(string)
	return e.settingWrite(c, rid, d, scope, name, target, cur, value)
}

// widenOK refuses an agent's change that widens an agent's power, unless comment is the founder's on a task the agent holds.
func (e *Env) widenOK(c *rpc.Conn, d settingsreg.Def, cur settingsreg.Item, name string, next, comment any) error {
	if c.Caller.Role != "agent" || !d.WidensFrom(cur.Value, next) { // a person's own change: the founder's, or a member's own machine
		return nil
	}
	if comment != nil {
		mid, ok := rpc.AsInt(comment)
		if !ok || mid <= 0 {
			return rpc.BadRequestError("comment is a comment's number", "comment", rpc.InvalidParams)
		}
		m, err := db.GetComment(e.DB, mid)
		if err != nil {
			return err
		}
		var holder string
		var open bool
		if m != nil {
			err := e.DB.QueryRow("SELECT owner, done_at IS NULL AND discarded_at IS NULL FROM tasks WHERE id = ?", m.TaskID).Scan(&holder, &open)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
		}
		var byOwner bool
		if m != nil {
			var err error
			if byOwner, err = addr.IsOwner(e.DB, m.Author); err != nil {
				return err
			}
		}
		switch {
		case m == nil:
			return rpc.NotFoundError(fmt.Sprintf("no comment %d", mid))
		case !byOwner:
			return rpc.Refused(fmt.Sprintf("comment %d is not an owner's: only an owner's own comment is their OK", mid), "founder", "")
		case holder != c.Caller.Key || !open:
			return rpc.Refused(fmt.Sprintf("comment %d is not on an open task you hold: name the founder's comment on your task", mid), "founder", "")
		}
		return nil
	}
	ask := "hl propose settings " + d.Key + "=<value>"
	if cur.Scope != settingsreg.Cluster {
		if name == "" {
			name = cur.Target
		}
		if ws, n, err := paths.AgentNamed(e.DB, name); err == nil && n != "" && cur.Scope == settingsreg.Agent { // a key: hl takes the name
			name = ws + "/" + n
		}
		ask += " --" + cur.Scope + " " + name
	}
	return rpc.Refused(fmt.Sprintf("%s %s widens what an agent may do, which takes the founder's OK: ask with `%s --why \"...\"`, or name the founder's comment that orders it (--comment <id>)",
		d.Key, whatWidens(d), ask), "founder", "")
}

func whatWidens(d settingsreg.Def) string {
	return map[string]string{settingsreg.Off: "turned off", settingsreg.On: "turned on", settingsreg.Raise: "raised", settingsreg.Add: "with an entry added",
		settingsreg.Remove: "with an entry taken out", settingsreg.Any: "changed"}[d.Widens]
}

// settingWrite writes value (nil: back to the default) where d is kept, through the write that keeps it.
func (e *Env) settingWrite(c *rpc.Conn, rid string, d settingsreg.Def, scope, name, target string, cur settingsreg.Item, value any) (any, error) {
	switch {
	case d.Store() == "node":
		if settingsreg.Same(orDefault(value, cur.Default), cur.Value) {
			return c.Effect(func(*sql.Tx) (map[string]any, error) {
				return map[string]any{"accepted": true, "said": d.Key + " is so already"}, nil
			})
		}
		return e.nodeWrite(c, d, target, value)
	case scope == settingsreg.Device:
		return e.appWrite(c, d, target, value)
	case d.Store() == "account":
		if e.AccountSet == nil {
			return nil, rpc.Refused("this daemon keeps no accounts", "state", "")
		}
		return e.accountWrite(c, d, target, cur, value)
	case d.StoreAt(scope) == "workspace":
		return e.workspaceWrite(c, d, name, target, orDefault(value, cur.Default))
	case d.Store() == "env":
		var text *string
		if value != nil {
			v := value.(string)
			text = &v
		}
		where := "for the " + scope
		if target != "" {
			where += " " + name
		}
		return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if err := team.SetEnv(tx, scope, target, team.EnvName(d.Key), text); err != nil {
				return nil, err
			}
			if err := settingsreg.Record(tx, scope, target, d.Key, c.Caller.Actor(), time.Now().Unix()); err != nil {
				return nil, err
			}
			msg := fmt.Sprintf("%s set %s", d.Key, where)
			if value == nil {
				msg = fmt.Sprintf("%s's own value taken away %s", d.Key, where)
			}
			return map[string]any{"accepted": true, "said": msg}, nil
		})
	case d.Store() == "rule":
		params := map[string]any{"key": d.Key, "value": value, "request_id": rid}
		if scope == settingsreg.Workspace {
			params["workspace"] = name
		}
		return e.workspaceRuleSet(c, params)
	case d.Store() == "field" && scope == settingsreg.Agent:
		next := value
		if value == nil && d.Key != "handoff_note" { // a reset handoff note has none of its own: it follows the cluster's
			next = cur.Default
		}
		return e.agentWrite(c, target, d.Key, next)
	}
	if e.ClusterSet == nil {
		return nil, rpc.Refused("this daemon writes no cluster settings", "state", "")
	}
	params := map[string]any{"changes": map[string]any{d.ClusterKey(): value}, "request_id": rid}
	if scope == settingsreg.Agent {
		params["agent"] = target
	}
	return e.ClusterSet(c, params)
}

// appWrite has the device's Mac app use the channel value (nil: its build's own), and keeps who changed it once the app took it.
func (e *Env) appWrite(c *rpc.Conn, d settingsreg.Def, node string, value any) (any, error) {
	pick, _ := value.(string)
	if value != nil && !slices.Contains(d.Choices, pick) {
		return nil, rpc.BadRequestError(fmt.Sprintf("%s is one of %s", d.Key, strings.Join(d.Choices, ", ")), "value", rpc.InvalidParams)
	}
	if e.SetAppChannel == nil {
		return nil, rpc.Refused("this daemon reaches no Mac app", "app", "")
	}
	if err := e.SetAppChannel(node, pick); err != nil {
		return nil, err
	}
	said := fmt.Sprintf("%s set to %s on %s", d.Key, pick, node)
	if value == nil {
		said = fmt.Sprintf("%s back to its build's own on %s", d.Key, node)
	}
	return deviceDone(c, node, d.Key, said)
}

// agentWrite writes one of an agent's own fields, and keeps who asked for the restart that applies it.
func (e *Env) agentWrite(c *rpc.Conn, agent, key string, value any) (any, error) {
	moves := ""
	if key == "model" {
		to, why, err := e.toolMove(e.roster(), agent, value)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, rpc.Refused("not saved: "+why, "", "")
		}
		if to != "" {
			moves = "; it moves to " + team.ToolTitle(to)
		}
	}
	why, err := e.roster().SetField(agent, key, value)
	if err != nil {
		return nil, err
	}
	if why != "" {
		return nil, rpc.Refused("not saved: "+why, "", "")
	}
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := db.SetMeta(tx, db.SettingsByMeta(agent), by); err != nil {
			return nil, err
		}
		if err := settingsreg.Record(tx, settingsreg.Agent, agent, key, by, time.Now().Unix()); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": fmt.Sprintf("saved: %s %s%s", key, settingsreg.TextOf(value), moves)}, nil
	})
}

// toolMove is the tool model moves agent to, "" for its own or a model of no known tool (SetField refuses that); why refuses a tool agent
// may not use (Tools): one with no account it may run on. setting.set and a team diff's settings step both ask it.
func (e *Env) toolMove(r *team.Roster, agent string, model any) (to, why string, err error) {
	text, _ := model.(string)
	cfg, err := r.Read(agent)
	if err != nil {
		return "", "", err
	}
	own, _, _ := team.Parts(cfg)
	vendor, _, ok := team.ModelTool(team.ToolModels(e.Home), own, text)
	if !ok || vendor == own {
		return "", "", nil
	}
	var tools []string
	if e.Tools != nil {
		tools = e.Tools(agent) // nil while no one can say yet: nothing is refused for it
	}
	if tools != nil && !slices.Contains(tools, vendor) {
		return "", fmt.Sprintf("%s has no account this agent may run on (logged in, added by its owner, allowed by its workspace, not paused)",
			team.ToolTitle(vendor)), nil
	}
	return vendor, "", nil
}

// orDefault is value, or for a reset (nil) the default it goes back to.
func orDefault(value, def any) any {
	if value == nil {
		return def
	}
	return value
}

// deviceDone keeps who changed key on node, a change made already outside the database, and answers said.
func deviceDone(c *rpc.Conn, node, key, said string) (any, error) {
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := settingsreg.Record(tx, settingsreg.Device, node, key, by, time.Now().Unix()); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": said}, nil
	})
}
