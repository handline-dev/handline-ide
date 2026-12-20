package proposalwrites

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/protocol/rpc"
)

// A settings proposal is an agent's ask for settings at one scope (`hl propose settings <key>=<value> ... [--agent|--workspace|--device|
// --account <name>]`): any registry key kept there, its value as text. The founder's Allow sets each pair through setting.set, as the
// founder.

// draftSettings is the settings proposal args ask for, or why there is none.
func (e *Env) draftSettings(by string, args map[string]any, why string) (*Prop, string, error) {
	return e.settingsDraft(by, args, why, nil)
}

// addSandbox is the key of the one sandbox_allow entry a settings proposal adds (`hl propose sandbox`): its kind and value.
const addSandbox = "add.sandbox_allow"

// settingsDraft is draftSettings; entry is `hl propose sandbox`'s spelling, the one way an agent asks for its sandbox_allow: that entry,
// which the Allow adds to the agent's list as it is then.
func (e *Env) settingsDraft(by string, args map[string]any, why string, entry *team.SandboxEntry) (*Prop, string, error) {
	if why = strings.TrimSpace(why); why == "" {
		return nil, "say why: the owner is being asked to decide, not to rubber-stamp", nil
	}
	scope, name, err := settingsreg.ScopeParam(args)
	if err != nil {
		return nil, err.Error(), nil
	}
	if scope == settingsreg.Person {
		return nil, "a person's account_split is theirs alone to set: no one asks for it for them", nil
	}
	if n := argStr(args, "name"); n != "" && scope == settingsreg.Cluster { // the agent, as a team diff's step names it
		scope, name = settingsreg.Agent, n
	}
	if scope == settingsreg.Agent {
		if ws, agent, _ := paths.AgentNamed(e.DB, e.agentOf(by, name, nil)); agent != "" {
			name = ws + "/" + agent // setting.set takes a name, never a key
		}
	}
	var sets map[string]string
	var resets []string
	if entry == nil {
		var problem string
		if sets, resets, problem = askedPairs(args); problem != "" {
			return nil, problem, nil
		}
	}
	target, err := e.Settings.Target(scope, name)
	var nf *settingsreg.NotFound
	if errors.As(err, &nf) {
		return nil, nf.Error(), nil
	}
	if err != nil {
		return nil, "", err
	}
	_, asked := sets["sandbox_allow"]
	if (asked || slices.Contains(resets, "sandbox_allow")) && scope == settingsreg.Agent {
		return nil, "an agent asks for one sandbox entry at a time: hl propose sandbox <kind> [<value>] --why \"...\"", nil
	}
	about := target
	if scope != settingsreg.Agent {
		about = scope
		if name != "" {
			about += " " + name
		}
	}
	prop, err := newProp("settings", about, by, why)
	if err != nil {
		return nil, "", err
	}
	prop.set("scope", scope)
	switch scope {
	case settingsreg.Cluster:
	case settingsreg.Device:
		prop.set("name", target) // a device's name can change before the Allow; its node id does not
	default:
		prop.set("name", name)
	}
	if why, err := e.draftPairs(prop, sets, resets, scope, target); why != "" || err != nil {
		return nil, why, err
	}
	if entry != nil {
		prop.set(addSandbox, strings.TrimSpace(entry.Kind+" "+entry.Value))
	}
	if len(prop.sets())+len(prop.resets()) == 0 && entry == nil {
		return nil, team.Nothing + ": it is already so", nil
	}
	return prop, "", nil
}

// draftPairs puts on prop each pair of sets and each key of resets that changes something at scope, with the value it stands at now.
func (e *Env) draftPairs(prop *Prop, sets map[string]string, resets []string, scope, target string) (string, error) {
	for _, k := range sortedKeys(sets) {
		d, v, why := settingAsked(k, sets[k], scope)
		if why != "" {
			return why, nil
		}
		if why, err := e.storeProblem(d, scope, target, v); why != "" || err != nil {
			return why, err
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return "", err
		}
		if settingsreg.Same(cur.Value, v) {
			continue
		}
		prop.set("set."+k, settingsreg.TextOf(v))
		prop.set("was."+k, settingsreg.TextOf(cur.Value))
	}
	for _, k := range resets {
		d, why := resettable(k, scope)
		if why != "" {
			return why, nil
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return "", err
		}
		if !cur.Differs {
			continue
		}
		prop.set("reset."+k, settingsreg.TextOf(cur.Default))
		prop.set("was."+k, settingsreg.TextOf(cur.Value))
	}
	return "", nil
}

// storeProblem is why the place a value is kept refuses it past the registry's check, so the card never asks for what its Allow could not
// set: a rule names an account or an agent that exists.
func (e *Env) storeProblem(d settingsreg.Def, scope, target string, v any) (string, error) {
	if d.Store() == "env" {
		return e.secretEnvProblem(d.Label, scope, target)
	}
	if d.Store() != "rule" {
		return "", nil
	}
	ws := int64(team.MachineRules)
	if scope == settingsreg.Workspace {
		id, err := strconv.ParseInt(target, 10, 64)
		if err != nil {
			return "", err
		}
		ws = id
	}
	_, _, why, err := e.ruleValue(e.DB, ws, d.Key, v)
	return why, err
}

// secretEnvProblem refuses a variable named as a secret kept for scope's target, there or at a wider scope: its value would be the
// secret's, which never sits in a proposal, so it is asked for with the secret's own ask.
func (e *Env) secretEnvProblem(name, scope, target string) (string, error) {
	kept, err := e.secretsInForce(scope, target)
	if err != nil {
		return "", err
	}
	for _, s := range kept {
		if s.Name == name {
			return fmt.Sprintf("%s is a secret kept for the %s: its value never sits in a proposal; ask with hl propose secret %s --why \"...\"",
				name, s.Scope, name), nil
		}
	}
	return "", nil
}

// askedPairs are args' sets, each value text as `hl propose settings` writes it, and its resets, keys put back to their default at the
// scope; a key once among them.
func askedPairs(args map[string]any) (map[string]string, []string, string) {
	raw, _ := args["sets"].(map[string]any)
	list, _ := args["resets"].([]any)
	if len(raw)+len(list) == 0 {
		return nil, nil, "name the settings to change, key to value, or --reset KEY"
	}
	out := map[string]string{}
	for k, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, nil, k + " is text, as `hl propose settings` writes it"
		}
		out[k] = s
	}
	var resets []string
	for _, x := range list {
		k, ok := x.(string)
		switch _, set := out[k]; {
		case !ok || k == "":
			return nil, nil, "resets are setting keys"
		case set || slices.Contains(resets, k):
			return nil, nil, k + " is named twice: set it or reset it, once"
		}
		resets = append(resets, k)
	}
	slices.Sort(resets)
	return out, resets, ""
}

// resettable is key's setting, or why it has no default to go back to at scope.
func resettable(key, scope string) (settingsreg.Def, string) {
	d, ok := settingsreg.Lookup(key)
	switch {
	case !ok:
		return d, notASetting(key)
	case !d.Has(scope):
		return d, fmt.Sprintf("%s is kept at %s, not at %s", key, strings.Join(d.Scopes, " and "), scope)
	case key == "cluster_name" || key == "repo":
		return d, key + " has no default to go back to"
	}
	return d, ""
}

// notASetting is the refusal of a key no setting has; a name a secret could have is pointed at the secret's own ask, since a secret's
// value never sits in a proposal.
func notASetting(key string) string {
	if secrets.CheckName(key) == nil {
		return fmt.Sprintf("%s is not a setting (hl settings lists them); a secret is asked for by name, its value never in a proposal: "+
			"hl propose secret %s --why \"...\"", key, key)
	}
	return fmt.Sprintf("%s is not a setting: hl settings lists them", key)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// settingAsked is key's setting and text as its value at scope, or why it is none there.
func settingAsked(key, text, scope string) (settingsreg.Def, any, string) {
	d, ok := settingsreg.Lookup(key)
	switch {
	case !ok:
		return d, nil, notASetting(key)
	case !d.Has(scope):
		return d, nil, fmt.Sprintf("%s is kept at %s, not at %s", key, strings.Join(d.Scopes, " and "), scope)
	}
	v, ok := settingsreg.ParseText(d, strings.TrimSpace(text))
	if !ok {
		return d, nil, fmt.Sprintf("%s takes a %s value, not %q", key, d.Kind, text)
	}
	if _, why := d.Check(scope, v); why != "" {
		return d, nil, why
	}
	return d, v, ""
}

// applySettings sets each pair of a settings proposal through setting.set, as founder, whose Allow it is, and puts each reset key back to
// its default there (setting.set reset): each only while it still stands as the card showed it. A pair refused leaves the ones before it
// set, and says so.
func (e *Env) applySettings(prop *Prop, founder rpc.Caller) (bool, string, error) {
	if e.srv == nil {
		return false, "this daemon sets no settings by a proposal", nil
	}
	scope, name := prop.str("scope"), prop.str("name")
	target, err := e.Settings.Target(scope, name)
	var nf *settingsreg.NotFound
	if errors.As(err, &nf) {
		return false, nf.Error(), nil
	}
	if err != nil {
		return false, "", err
	}
	calls, why, err := e.settingCalls(prop, scope, target)
	if why != "" || err != nil {
		return false, why, err
	}
	if len(calls) == 0 { // the one sandbox entry it adds is there already
		return false, team.Nothing + ": it is already so", nil
	}
	var said []string
	for _, params := range calls {
		key, _ := params["key"].(string)
		params["request_id"] = "proposal-" + prop.id() + "-" + key
		if scope != settingsreg.Cluster {
			params[scope] = name
		}
		sent, err := asSent(params)
		if err != nil {
			return false, "", err
		}
		res, err := e.srv.Dispatch(founder, "hl", "", "setting.set", sent)
		var re *rpc.Error
		if errors.As(err, &re) {
			why := key + ": " + re.Message
			if len(said) > 0 {
				why += " (set before it: " + strings.Join(said, "; ") + ")"
			}
			return false, why, nil
		}
		if err != nil {
			return false, "", err
		}
		out, _ := res.(map[string]any)
		text, _ := out["said"].(string)
		said = append(said, text)
	}
	if err := e.byProposer(prop, scope, target); err != nil {
		return false, "", err
	}
	return true, strings.Join(said, "; "), nil
}

// settingCalls are the setting.set params of each pair and reset of prop, every one checked before any is sent: why refuses one that is
// not now as the card showed it.
func (e *Env) settingCalls(prop *Prop, scope, target string) ([]map[string]any, string, error) {
	stale := func(key string) string { return key + " is not now as the proposal shows it: raise it again" }
	var calls []map[string]any
	for _, kv := range prop.setPairs() {
		d, v, why := settingAsked(kv[0], kv[1], scope)
		if why != "" {
			return nil, why, nil
		}
		if why, err := e.storeProblem(d, scope, target, v); why != "" || err != nil {
			return nil, why, err
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return nil, "", err
		}
		if !prop.has("was."+kv[0]) || settingsreg.TextOf(cur.Value) != prop.str("was."+kv[0]) || settingsreg.TextOf(v) != kv[1] {
			return nil, stale(kv[0]), nil
		}
		calls = append(calls, map[string]any{"key": kv[0], "value": v})
	}
	resets := prop.resets()
	for _, k := range sortedKeys(resets) {
		d, why := resettable(k, scope)
		if why != "" {
			return nil, why, nil
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return nil, "", err
		}
		if !prop.has("was."+k) || settingsreg.TextOf(cur.Value) != prop.str("was."+k) || settingsreg.TextOf(cur.Default) != resets[k] {
			return nil, stale(k), nil
		}
		calls = append(calls, map[string]any{"key": k, "reset": true})
	}
	if prop.has(addSandbox) {
		kind, value, _ := strings.Cut(prop.str(addSandbox), " ")
		entry := team.SandboxEntry{Kind: kind, Value: value}
		if why := team.SandboxEntryProblem(kind, value); why != "" || scope != settingsreg.Agent {
			return nil, stale("sandbox_allow"), nil
		}
		d, _ := settingsreg.Lookup("sandbox_allow")
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return nil, "", err
		}
		if next, added := withEntry(cur.Value, entry); added {
			calls = append(calls, map[string]any{"key": "sandbox_allow", "value": next})
		}
	}
	return calls, "", nil
}

// asSent is params as a client's call carries them: through JSON, numbers as json.Number.
func asSent(params map[string]any) (map[string]any, error) {
	b, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var out map[string]any
	return out, d.Decode(&out)
}

// byProposer names the proposer as who changed each pair, and for an agent who asked for the restart that applies it: setting.set
// kept the founder, whose Allow it ran on.
func (e *Env) byProposer(prop *Prop, scope, target string) error {
	by := prop.str("requested_by")
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // a no-op once committed
	now := time.Now().Unix()
	keys := sortedKeys(prop.resets())
	for _, kv := range prop.setPairs() {
		keys = append(keys, kv[0])
	}
	if prop.has(addSandbox) {
		keys = append(keys, "sandbox_allow")
	}
	for _, k := range keys {
		if err := settingsreg.Record(tx, scope, target, k, by, now); err != nil {
			return err
		}
	}
	if scope == settingsreg.Agent {
		if err := db.SetMeta(tx, db.SettingsByMeta(target), by); err != nil {
			return err
		}
	}
	return tx.Commit()
}
