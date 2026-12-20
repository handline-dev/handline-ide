package settingsreg

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/textsafe"
)

// ContextKMin and ContextKMax bound context_k, in thousands of tokens: below the least a session hands off before it does any work,
// and no model reads more than the most.
const (
	ContextKMin = 20
	ContextKMax = 2000
)

// ClusterNameMax is how long a cluster name may be, in characters.
const ClusterNameMax = 40

// HostsMax is how many hosts network_addresses may name.
const HostsMax = 16

const clusterNameCheck = "cluster name"

// Check is v as the value d keeps at scope, or why it is none: the one check of a setting's value, which every writer calls (setting.set,
// a settings proposal, a bundle's settings step, workspace.rule.set). nil is no value of its own, which every setting but the cluster's
// name may have.
func (d Def) Check(scope string, v any) (any, string) {
	if v == nil && d.valueCheck != clusterNameCheck {
		return nil, ""
	}
	if d.store == storeRule { // a rule's own parse names its kind in its words
		value, err := team.ParseRule(d.Key, v)
		if err != nil {
			return nil, err.Error()
		}
		return value, ""
	}
	if !d.KindOK(v) && d.valueCheck != clusterNameCheck {
		return nil, fmt.Sprintf("%s takes a %s value", d.Key, d.Kind)
	}
	switch at := d.StoreAt(scope); {
	case d.inConfig(scope):
		return d.configValue(v)
	case at == storeField:
		if n, ok := asInt(v); d.Kind == Int && ok && !inRange(d, n) {
			return nil, fmt.Sprintf("%s is %s", d.Key, wholeNumber(d.Min, d.Max))
		}
		if why := team.FieldProblem(d.Key, v); why != "" {
			return nil, why
		}
	case at == storeEnv:
		if strings.ContainsRune(v.(string), 0) {
			return nil, "a variable's value holds no NUL" // exec refuses it, and every launch in its scope with it
		}
	case at == storeApp:
		if !slices.Contains(d.Choices, v.(string)) {
			return nil, fmt.Sprintf("%s is one of %s", d.Key, strings.Join(d.Choices, ", "))
		}
	default:
		if why := d.bad(v); why != "" {
			return nil, why
		}
	}
	return v, ""
}

// EffortProblem is why effort is no agent's effort, or "": the effort setting's own Check, which a new agent's effort (an add
// proposal, session.create) is held to as any write of the setting is.
func EffortProblem(effort string) string {
	d, _ := Lookup("effort")
	_, why := d.Check(Agent, effort)
	return why
}

// RefusalField is the field Check's refusal of v at scope names: a value of the kind kept in config.yaml or the board names its key there,
// as the cluster's settings are named; any other names the value.
func (d Def) RefusalField(scope string, v any) string {
	if d.inConfig(scope) && (d.KindOK(v) || d.valueCheck == clusterNameCheck) {
		return d.ClusterKey()
	}
	return "value"
}

func (d Def) inConfig(scope string) bool {
	at := d.StoreAt(scope)
	return at == storeConfig || at == storeMeta || at == storeField && scope == Cluster
}

func inRange(d Def, n int64) bool { return n >= d.Min && (d.Max == 0 || n <= d.Max) }

// configValue is v as config.yaml (or the board, for the cluster's name) keeps d, or why it is none; its words name config.yaml's key.
func (d Def) configValue(v any) (any, string) {
	key := d.ClusterKey()
	kind := d.valueCheck
	if kind == "" {
		kind = d.Kind
	}
	switch kind {
	case Bool:
		if b, ok := v.(bool); ok {
			return b, ""
		}
	case Choice:
		if m, ok := v.(string); ok && slices.Contains(d.Choices, m) {
			return m, ""
		}
	case config.HostNames:
		if l, ok := hostList(v); ok {
			return l, ""
		}
	case config.ModelName:
		if s, ok := v.(string); ok && config.ValidModel(s) {
			return s, ""
		}
	case config.EffortName:
		if s, ok := v.(string); ok && slices.Contains(team.ValidEffort, s) {
			return s, ""
		}
	case config.Folder:
		if s, ok := v.(string); ok && filepath.IsAbs(s) && !textsafe.HasUnsafe(s) {
			return filepath.Clean(s), ""
		}
	case clusterNameCheck:
		if n, ok := clusterName(v); ok {
			return n, ""
		}
	case Int:
		if n, ok := asInt(v); ok && inRange(d, n) {
			return n, ""
		}
	}
	what := map[string]string{Bool: "true or false",
		clusterNameCheck:  fmt.Sprintf("a name of 1 to %d characters on one line", ClusterNameMax),
		config.HostNames:  fmt.Sprintf("a list of at most %d different hosts from connection.addresses", HostsMax),
		config.Folder:     "an absolute folder path",
		config.ModelName:  fmt.Sprintf("a model name of at most %d characters, no spaces, not starting with -", config.ModelMax),
		config.EffortName: "one of " + strings.Join(team.ValidEffort, ", "),
		Choice:            orList(d.Choices), Int: wholeNumber(d.Min, d.Max)}[kind]
	if kind == clusterNameCheck { // a cluster always has a name
		return nil, fmt.Sprintf("%s is %s", key, what)
	}
	return nil, fmt.Sprintf("%s is %s, or null", key, what)
}

// clusterName is v as a cluster name: trimmed, 1 to ClusterNameMax characters on one line.
func clusterName(v any) (string, bool) {
	s, ok := v.(string)
	s = strings.TrimSpace(s)
	return s, ok && s != "" && !textsafe.HasUnsafe(s) && utf8.RuneCountInString(s) <= ClusterNameMax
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

// What a change of a setting does to a running session.
const (
	EffectNextSession = "next_session" // a launch reads it: from the session's next fresh start (a person's change starts one at an idle moment)
	EffectTold        = "told"         // a kept rule: the session is told of it in a message
	EffectNone        = "none"         // the daemon or the app reads it as it goes: nothing waits on a session
)

// launchRead are the settings a launch reads into the session it starts (lifecycle's FingerprintParts and what Build reads with them).
var launchRead = []string{"model", "effort", config.NewModel["codex"].Name, config.NewEffort["codex"].Name, "mode", "browser", "sandbox",
	"sandbox_allow", "repo", "session_mode"}

// Effect is what a change of d does to a running session, as the tick applies it (tick.ApplySettings): a kept rule is told unless a
// session keeps it until its next start, an environment variable and what a launch reads wait for the next fresh start, the rest
// take effect as they are read.
func (d Def) Effect() string {
	switch {
	case d.store == storeRule && !team.RuleAtNextStart(d.Key):
		return EffectTold
	case d.store == storeRule, d.store == storeEnv, slices.Contains(launchRead, d.Key):
		return EffectNextSession
	}
	return EffectNone
}
