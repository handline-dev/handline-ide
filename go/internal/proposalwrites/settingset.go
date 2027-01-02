package proposalwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// setting.set is the one write of a setting at any scope, by the registry. A setting changes only with the owner's consent: an agent's
// change takes the owner's OK (a proposal, whose Allow, or a comment of theirs it names, writes it here as the owner). reset puts
// the value back to its default at that scope.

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
	if c.Caller.Role == "member" && d.Store() != "node" && d.Store() != "person" {
		return nil, rpc.Refused("a member sets only their own machine's cpu_limit_pct, cellular_limit, own_tasks and share, and their own account_split", "role", "")
	}
	reset := p["reset"] == true
	value, given := p["value"]
	switch {
	case reset && given:
		return nil, bad("give value or reset, not both", "value")
	case !reset && (!given || value == nil):
		return nil, bad("value is the setting's new value; reset puts back its default", "value")
	case reset && noDefault(d.Key):
		return nil, bad(key+" has no default to go back to", "reset")
	}
	if !reset {
		if _, why := d.Check(scope, value); why != "" {
			return nil, bad(why, d.RefusalField(scope, value))
		}
	}
	if scope == settingsreg.Person && c.Caller.Role != "agent" && devices.PersonOf(c) != name { // an agent only asks: the person answers
		return nil, rpc.Refused("account_split is set only by the person whose accounts it places", "person", "")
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
	if c.Caller.Role == "agent" {
		return e.askSetting(c, p, d, value, reset)
	}
	if reset {
		value = nil
		if !cur.Differs && d.Key != settingsreg.OwnTasksKey {
			return c.Effect(func(*sql.Tx) (map[string]any, error) {
				return map[string]any{"accepted": true, "said": key + " is at its default already"}, nil
			})
		}
	}
	rid, _ := p["request_id"].(string)
	return e.settingWrite(c, rid, d, scope, name, target, cur, value)
}

// askSetting is an agent's change: it is not made, and the call opens a settings proposal, which the owner's Allow applies (or their
// comment it names, by `hl propose settings --comment`). A person's own change (an owner's, or a member's own machine) is theirs to make.
func (e *Env) askSetting(c *rpc.Conn, p map[string]any, d settingsreg.Def, value any, reset bool) (any, error) {
	args := map[string]any{}
	for k, v := range p {
		switch k {
		case "key", "value", "reset", "request_id":
		default:
			args[k] = v
		}
	}
	why := "Set " + d.Key + " to " + settingsreg.TextOf(value)
	if reset {
		args["resets"] = []any{d.Key}
		why = "Put " + d.Key + " back to its default"
	} else {
		args["sets"] = map[string]any{d.Key: settingsreg.TextOf(value)}
	}
	prop, problem, err := e.settingsDraft(c.Caller.Actor(), args, why, nil)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return refuse("%s", problem)
	}
	if err := e.writeDown(c, prop); err != nil {
		return nil, err
	}
	return e.askedReply(c, prop, why)
}

// settingWrite writes value (nil: back to the default) where d is kept, through the write that keeps it.
func (e *Env) settingWrite(c *rpc.Conn, rid string, d settingsreg.Def, scope, name, target string, cur settingsreg.Item, value any) (any, error) {
	switch {
	case d.Store() == "node":
		// A pick of own_tasks is written though the value stays: it also ends the person's Solo on another device.
		if d.Key != settingsreg.OwnTasksKey && settingsreg.Same(orDefault(value, cur.Default), cur.Value) {
			return c.Effect(func(*sql.Tx) (map[string]any, error) {
				return map[string]any{"accepted": true, "said": d.Key + " is so already"}, nil
			})
		}
		return e.nodeWrite(c, d, target, value)
	case d.Store() == "person":
		return e.personWrite(c, d, target, value)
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
		if value == nil && d.Key != "mode" { // a mode's default written as its own would meet the workspace's mode_max
			next = cur.Default
		}
		return e.agentWrite(c, target, d.Key, next)
	}
	if e.ClusterSet == nil {
		return nil, rpc.Refused("this daemon writes no team settings", "state", "")
	}
	params := map[string]any{"changes": map[string]any{d.ClusterKey(): value}, "request_id": rid}
	if scope == settingsreg.Agent {
		params["agent"] = target
	}
	return e.ClusterSet(c, params)
}

// personWrite keeps the person's own account_split (nil: none, which is manual), and has each of their accounts' rows told again, whose
// placement_ask it moves.
func (e *Env) personWrite(c *rpc.Conn, d settingsreg.Def, person string, value any) (any, error) {
	split, _ := value.(string) // checked by setting.set (Def.Check)
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := team.SetAccountSplit(tx, person, split); err != nil {
			return nil, err
		}
		if err := settingsreg.Record(tx, settingsreg.Person, person, d.Key, c.Caller.Actor(), time.Now().Unix()); err != nil {
			return nil, err
		}
		said := map[string]string{"": "account_split taken away: agents stay on their accounts",
			config.SplitAuto: "agents are placed on the account with room", config.SplitManual: "agents stay on their accounts"}[split]
		return map[string]any{"accepted": true, "said": said}, nil
	})
	if err != nil || e.AccountChanged == nil {
		return out, err
	}
	accts, err := team.AccountsOf(e.DB, person)
	if err != nil {
		e.logf("account_split: %s's accounts not read, so not told: %v", person, err)
	}
	for _, a := range slices.Sorted(maps.Keys(accts)) {
		e.AccountChanged(a)
	}
	return out, nil
}

// agentWrite writes one of an agent's own fields, and keeps who asked for the restart that applies it.
func (e *Env) agentWrite(c *rpc.Conn, agent, key string, value any) (any, error) {
	by := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		said, why, err := e.fieldWrite(team.NewRosterOn(tx, e.Home), tx, agent, agent, key, value, by)
		if err != nil {
			return nil, err
		}
		if why != "" {
			return nil, rpc.Refused("not saved: "+why, "", "")
		}
		if note, err := e.runningNote(tx, agent, key, value); err != nil {
			return nil, err
		} else if note != "" {
			said += ". " + note
		}
		return map[string]any{"accepted": true, "said": "saved: " + said}, nil
	})
}

// runningNote says what a new model or effort means for the session running on the old one: it switches when its turn ends. "" for any
// other setting, a session that runs on it already, or none running.
func (e *Env) runningNote(q db.Q, agent, key string, value any) (string, error) {
	if key != "model" && key != "effort" {
		return "", nil
	}
	if e.Live != nil {
		if live, ok := e.Live(); ok && !live[agent] {
			return "", nil
		}
	}
	r, err := team.RunningLaunchOf(q, agent)
	to, _ := value.(string)
	if err != nil || r == nil || to == "" || !r.Differs(key, to) {
		return "", err
	}
	when := "switches when its turn ends"
	if at, err := team.SwitchOf(q, agent); err != nil {
		return "", err
	} else if at == team.SwitchNextOpen {
		when = "changes at its next fresh start"
	}
	return fmt.Sprintf("Its running session (%s) %s.", r.Of(key), when), nil
}

// fieldWrite writes one of agent's own fields through r and keeps on q who changed it and who asked for the restart that applies it,
// under key ("" for an agent the same team diff adds: nothing is kept); setting.set and a team diff's settings step both write by it.
func (e *Env) fieldWrite(r *team.Roster, q db.Q, agent, key, field string, value any, by string) (said, why string, err error) {
	moves := ""
	if field == "model" {
		to, why, err := e.toolMove(r, agent, value)
		if why != "" || err != nil {
			return "", why, err
		}
		if to != "" {
			moves = "; it moves to " + team.ToolTitle(to)
		}
	}
	if why, err := writeSwitched(r, q, agent, key, field, value, by); why != "" || err != nil {
		return "", why, err
	}
	return fmt.Sprintf("%s %s%s", field, settingsreg.TextOf(value), moves), "", nil
}

var errFieldRefused = errors.New("the field was refused")

// writeSwitched is settingsreg.WriteField, booking the switch an open session takes a new model or effort by, with what puts the
// earlier values back.
func writeSwitched(r *team.Roster, q db.Q, agent, key, field string, value any, by string) (why string, err error) {
	write := func() (err error) {
		why, err = settingsreg.WriteField(r, q, agent, key, field, value, by, time.Now().Unix())
		if err == nil && why != "" {
			return errFieldRefused
		}
		return err
	}
	if key == "" || field != "model" && field != "effort" {
		if err := write(); !errors.Is(err, errFieldRefused) {
			return why, err
		}
		return why, nil
	}
	changes, err := team.ModelChanges(q, key, write)
	if errors.Is(err, errFieldRefused) {
		return why, nil
	}
	if err != nil || len(changes) == 0 {
		return "", err
	}
	running, err := team.RunningLaunchOf(q, key)
	if err != nil || running == nil {
		return "", err
	}
	target, err := team.SwitchTarget(q, r.Home, key, nil)
	if err != nil {
		return "", err
	}
	if len(target) == 0 { // set back to what the session runs on: nothing is left to switch
		return "", sessionstate.DropSwitch(q, key)
	}
	return "", sessionstate.BookSwitch(q, key, by, changes, time.Now().Unix())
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

// noDefault is whether key is a setting that has no default to go back to.
func noDefault(key string) bool {
	return key == "cluster_name" || key == "repo" || key == settingsreg.UpdateChannelKey
}
