package adminwrites

import (
	"database/sql"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/settings"
	"github.com/handline/handline/go/taskboard/handoff"
)

// settings.set: the founder's timings and switches, config.yaml's own names, written in one step so nothing is written if any key is refused.
// A key set to null is removed (back to the default).

const (
	cname  = "cluster name"
	line   = "line"
	hosts  = "hosts"
	ports  = "lo-hi"
	model  = "model"
	effort = "effort"
	folder = "folder"
)

// HostsMax is how many hosts network_addresses may name.
const HostsMax = 16

// LineMax is how long a one-line text setting may be, in characters.
const LineMax = 4000

// PromptMin is the shortest handoff prompt kept, in characters; a blank one means the built-in.
const PromptMin = 20

// settingOf is the setting config.yaml keeps globally under key, as the registry lists it.
func settingOf(key string) (settingsreg.Def, bool) {
	for _, d := range settingsreg.ConfigKeys() {
		if d.ClusterKey() == key {
			return d, true
		}
	}
	return settingsreg.Def{}, false
}

// perAgent is whether key has a per-agent value settings.set writes to the agent's row.
func perAgent(key string) bool { return slices.Contains(settingsreg.AgentConfigKeys(), key) }

// joinLines is a handoff prompt as one line: the line breaks typed in the box become one space, and the ends are trimmed.
func joinLines(s string) string {
	var parts []string
	for _, l := range strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if l = strings.TrimSpace(l); l != "" {
			parts = append(parts, l)
		}
	}
	return strings.Join(parts, " ")
}

// hostList is v as a list of hosts: at most HostsMax, each named once, none blank.
func hostList(v any) ([]any, bool) {
	l, ok := v.([]any)
	if !ok || len(l) > HostsMax {
		return nil, false
	}
	seen := map[string]bool{}
	out := []any{}
	for _, h := range l {
		s, ok := h.(string)
		if !ok || strings.TrimSpace(s) == "" || textsafe.HasUnsafe(s) || seen[s] {
			return nil, false
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, true
}

// settingValue is v if it is what key takes, as the value to write.
func settingValue(key string, v any) (any, error) {
	if s, ok := v.(string); ok && key == handoff.PromptKey {
		s = joinLines(s)
		if n := utf8.RuneCountInString(s); n > 0 && n < PromptMin {
			return nil, badParam("Too short to guide a note. Leave it blank for the built-in.", key)
		}
		v = s
	}
	d, _ := settingOf(key)
	kind := d.Check
	if kind == "" {
		kind = d.Kind
	}
	switch kind {
	case settingsreg.Bool:
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case settingsreg.Choice:
		if m, ok := v.(string); ok && slices.Contains(d.Choices, m) {
			return m, nil
		}
	case hosts:
		if l, ok := hostList(v); ok {
			return l, nil
		}
	case ports:
		if s, ok := v.(string); ok {
			if lo, hi, ok := leases.ParsePortRange(s); ok {
				return fmt.Sprintf("%d-%d", lo, hi), nil
			}
		}
	case model:
		if s, ok := v.(string); ok && team.ValidModelName(s) {
			return s, nil
		}
	case effort:
		if s, ok := v.(string); ok && slices.Contains(team.ValidEffort, s) {
			return s, nil
		}
	case folder:
		if s, ok := v.(string); ok && filepath.IsAbs(s) && !textsafe.HasUnsafe(s) {
			return filepath.Clean(s), nil
		}
	case cname:
		if n, ok := clusterName(v); ok {
			return n, nil
		}
	case line:
		// config.yaml holds one line: a newline or another control character is refused, not written.
		if s, ok := v.(string); ok && !textsafe.HasUnsafe(s) && utf8.RuneCountInString(s) <= LineMax {
			return s, nil
		}
	case settingsreg.Int:
		if n, ok := rpc.AsInt(v); ok && n >= d.Min && (d.Max == 0 || n <= d.Max) {
			return n, nil
		}
	}
	what := map[string]string{settingsreg.Bool: "true or false", line: fmt.Sprintf("one line of text, at most %d characters", LineMax),
		cname:  fmt.Sprintf("a name of 1 to %d characters on one line", ClusterNameMax),
		hosts:  fmt.Sprintf("a list of at most %d different hosts from connection.addresses", HostsMax),
		folder: "an absolute folder path",
		ports:  "a range of ports like 4000-4999, from 1 to 65535",
		model:  fmt.Sprintf("a model name of at most %d characters, no spaces, not starting with -", team.ModelMax), effort: "one of " + strings.Join(team.ValidEffort, ", "),
		settingsreg.Choice: orList(d.Choices), settingsreg.Int: wholeNumber(d.Min, d.Max)}[kind]
	if kind == cname { // a cluster always has a name
		return nil, badParam(fmt.Sprintf("%s is %s", key, what), key)
	}
	return nil, badParam(fmt.Sprintf("%s is %s, or null", key, what), key)
}

// orList is choices as words: "a, b or c".
func orList(choices []string) string {
	if len(choices) < 2 {
		return strings.Join(choices, "")
	}
	return strings.Join(choices[:len(choices)-1], ", ") + " or " + choices[len(choices)-1]
}

func wholeNumber(lo, hi int64) string {
	if hi == 0 {
		return fmt.Sprintf("a whole number, at least %d", lo)
	}
	return fmt.Sprintf("a whole number from %d to %d", lo, hi)
}

func (e *Env) settingsSet(c *rpc.Conn, p map[string]any) (any, error) {
	changes, ok := p["changes"].(map[string]any)
	if !ok || len(changes) == 0 {
		return nil, badParam("changes is an object of settings", "changes")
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
		if key == "token_prices" && v != nil {
			return nil, badParam("token_prices is not served yet: config.yaml holds no nested value", key)
		}
		if _, known := settingOf(key); !known && key != "token_prices" {
			return nil, badParam(key+" is not a setting", "changes")
		}
		if v != nil || key == settings.ClusterNameKey {
			w, err := settingValue(key, v)
			if err != nil {
				return nil, err
			}
			values[key] = w
		}
		if p["agent"] != nil && !perAgent(key) {
			return nil, badParam(key+" has no per-agent value", "changes")
		}
	}
	if l, ok := values[usage.NetworkAddressesKey].([]any); ok && e.Network != nil {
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
			return nil, badParam("agent is an agent's name", "agent")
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
		if name, ok := values[settings.ClusterNameKey].(string); ok { // the board's, not config.yaml's
			if err := setClusterName(e.DB, name); err != nil {
				return nil, err
			}
		}
		cfg, err := e.readConfig()
		if err != nil {
			return nil, refused(err.Error(), "state")
		}
		for _, k := range keys {
			if k != settings.ClusterNameKey {
				cfg.set(k, values[k])
			}
		}
		if err := cfg.save(); err != nil {
			return nil, refused(err.Error(), "state")
		}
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
	_, placed := changes[placement.Key]
	_, build := changes[nodes.BuildAutoKey]
	_, named := changes[settings.ClusterNameKey]
	if (placed || build || named) && e.NodesChanged != nil {
		e.NodesChanged()
	}
	var more map[string]any
	if _, moved := changes[usage.NetworkAddressesKey]; moved && e.Network != nil {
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

// SettingsSet is settings.set, for setting.set to write a config.yaml value or an agent's override through.
func (e *Env) SettingsSet(c *rpc.Conn, p map[string]any) (any, error) { return e.settingsSet(c, p) }
