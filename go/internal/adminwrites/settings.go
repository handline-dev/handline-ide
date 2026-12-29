package adminwrites

import (
	"database/sql"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
)

// SettingsSet's keys: the founder's timings and switches, config.yaml's own names, written in one step so nothing is written if any key is refused.
// A key set to null is removed (back to the default).

// settingOf is the setting config.yaml keeps globally under key, as the registry lists it.
func settingOf(key string) (settingsreg.Def, bool) {
	for _, d := range settingsreg.ConfigKeys() {
		if d.ClusterKey() == key {
			return d, true
		}
	}
	return settingsreg.Def{}, false
}

// perAgent is whether key has a per-agent value SettingsSet writes to the agent's row.
func perAgent(key string) bool { return slices.Contains(settingsreg.AgentConfigKeys(), key) }

func (e *Env) settingsSet(c *rpc.Conn, p map[string]any) (any, error) {
	changes, ok := p["changes"].(map[string]any)
	if !ok || len(changes) == 0 {
		return nil, rpc.BadParam("changes is an object of settings", "changes")
	}
	keys := make([]string, 0, len(changes))
	for k := range changes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	agent, hasAgent := p["agent"].(string)
	values := map[string]any{}
	for _, key := range keys {
		v := changes[key]
		d, known := settingOf(key)
		if !known {
			return nil, rpc.BadParam(key+" is not a setting", "changes")
		}
		w, why := d.Check(settingsreg.Cluster, v)
		if why != "" {
			return nil, rpc.BadParam(why, key)
		}
		if w != nil {
			values[key] = w
		}
		if p["agent"] != nil && !perAgent(key) {
			return nil, rpc.BadParam(key+" has no per-agent value", "changes")
		}
	}
	if l, ok := values[config.NetworkAddresses.Name].([]any); ok && e.Network != nil {
		hs := make([]string, len(l))
		for i, h := range l {
			hs[i] = h.(string)
		}
		if err := e.Network.Known(hs); err != nil {
			return nil, err
		}
	}
	if p["agent"] != nil {
		if !hasAgent || agent == "" {
			return nil, rpc.BadParam("agent is an agent's name", "agent")
		}
		if _, err := e.agentNamed(p, "agent"); err != nil {
			return nil, err
		}
	}
	if hasAgent {
		var set []yamlcompat.Pair
		for _, k := range keys {
			set = append(set, yamlcompat.Pair{Key: k, Val: values[k]})
		}
		if err := team.NewRoster(e.Home).SetKeys(agent, set); err != nil {
			return nil, refused(err.Error(), "state")
		}
	} else {
		if name, ok := values[db.ClusterNameKey].(string); ok { // the board's, not config.yaml's
			if err := setClusterName(e.DB, name); err != nil {
				return nil, err
			}
		}
		channel, picked := values[settingsreg.UpdateChannelKey].(string) // the board's too
		if picked {
			if err := db.SetMeta(e.DB, settingsreg.UpdateChannelKey, channel); err != nil {
				return nil, err
			}
		}
		cfg, err := e.readConfig()
		if err != nil {
			return nil, refused(err.Error(), "state")
		}
		for _, k := range keys {
			if k != db.ClusterNameKey && k != settingsreg.UpdateChannelKey {
				cfg.set(k, values[k])
			}
		}
		if err := cfg.save(); err != nil {
			return nil, refused(err.Error(), "state")
		}
	}
	if _, picked := values[settingsreg.UpdateChannelKey]; picked && !hasAgent && e.ChannelSet != nil {
		e.ChannelSet()
	}
	said := make([]string, len(keys))
	for i, k := range keys {
		word := "set"
		if changes[k] == nil {
			word = "cleared"
		}
		said[i] = k + " " + word
	}
	out := strings.Join(said, ", ")
	if hasAgent {
		out += " for " + agent
	}
	_, named := changes[db.ClusterNameKey]
	if named && e.NodesChanged != nil {
		e.NodesChanged()
	}
	var more map[string]any
	if _, moved := changes[config.NetworkAddresses.Name]; moved && e.Network != nil {
		more = map[string]any{"unreachable_devices": e.Network.Relisten()}
	}
	scope, target := settingsreg.Cluster, ""
	if hasAgent {
		scope, target = settingsreg.Agent, agent
	}
	by, now := c.Caller.Actor(), time.Now().Unix()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		for _, k := range keys {
			if d, ok := settingOf(k); ok {
				if err := settingsreg.Record(tx, scope, target, d.Key, by, now); err != nil {
					return nil, err
				}
			}
		}
		res := map[string]any{"accepted": true, "said": out}
		maps.Copy(res, more)
		return res, nil
	})
}

// SettingsSet writes config.yaml values, or an agent's overrides (params changes, agent), for setting.set.
func (e *Env) SettingsSet(c *rpc.Conn, p map[string]any) (any, error) { return e.settingsSet(c, p) }
