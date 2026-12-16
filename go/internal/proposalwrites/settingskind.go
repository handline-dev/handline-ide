package proposalwrites

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// A settings proposal is an agent's ask for settings at one scope (`hl propose settings <key>=<value> ... [--agent|--workspace|--device|
// --account <name>]`): any registry key kept there, its value as text. The founder's Allow sets each pair through setting.set, as the
// founder. A settings step of a team diff names an agent's own fields, which it writes in the diff's transaction.

// draftSettings is the settings proposal args ask for, or why there is none.
func (e *Env) draftSettings(by string, args map[string]any, why string) (*Prop, string, error) {
	if why = strings.TrimSpace(why); why == "" {
		return nil, "say why: the owner is being asked to decide, not to rubber-stamp", nil
	}
	scope, name, err := settingsreg.ScopeParam(args)
	if err != nil {
		return nil, err.Error(), nil
	}
	if n := argStr(args, "name"); n != "" && scope == settingsreg.Cluster { // the agent, as a team diff's step names it
		scope, name = settingsreg.Agent, n
	}
	if scope == settingsreg.Agent {
		if ws, agent, _ := paths.AgentNamed(e.DB, e.agentOf(by, name, nil)); agent != "" {
			name = ws + "/" + agent // setting.set takes a name, never a key
		}
	}
	sets, problem := textSets(args)
	if problem != "" {
		return nil, problem, nil
	}
	target, err := e.Settings.Target(scope, name)
	var nf *settingsreg.NotFound
	if errors.As(err, &nf) {
		return nil, nf.Error(), nil
	}
	if err != nil {
		return nil, "", err
	}
	if _, asked := sets["sandbox_allow"]; asked && scope == settingsreg.Agent {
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
	for _, k := range sortedKeys(sets) {
		d, v, why := settingAsked(k, sets[k], scope)
		if why != "" {
			return nil, why, nil
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return nil, "", err
		}
		if settingsreg.Same(cur.Value, v) {
			continue
		}
		prop.set("set."+k, settingsreg.TextOf(v))
		prop.set("was."+k, settingsreg.TextOf(cur.Value))
	}
	if len(prop.sets()) == 0 {
		return nil, team.Nothing + ": it is already so", nil
	}
	return prop, "", nil
}

// textSets are args' sets, each value text as `hl propose settings` writes it.
func textSets(args map[string]any) (map[string]string, string) {
	raw, _ := args["sets"].(map[string]any)
	if len(raw) == 0 {
		return nil, "name the settings to change, key to value"
	}
	out := map[string]string{}
	for k, v := range raw {
		s, ok := v.(string)
		if !ok {
			return nil, k + " is text, as `hl propose settings` writes it"
		}
		out[k] = s
	}
	return out, ""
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
		return d, nil, fmt.Sprintf("%s is not a setting: hl settings lists them", key)
	case !d.Has(scope):
		return d, nil, fmt.Sprintf("%s is kept at %s, not at %s", key, strings.Join(d.Scopes, " and "), scope)
	}
	v, ok := settingsreg.ParseText(d, strings.TrimSpace(text))
	if !ok {
		return d, nil, fmt.Sprintf("%s takes a %s value, not %q", key, d.Kind, text)
	}
	why := d.Bad(v)
	if d.StoreAt(scope) == "field" {
		why = team.FieldProblem(key, v)
	}
	return d, v, why
}

// applySettings sets each pair of a settings proposal through setting.set, as founder, whose Allow it is: each only while it still
// stands as the card showed it. A pair refused leaves the ones before it set, and says so.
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
	var said []string
	refused := func(why string) (bool, string, error) {
		if len(said) > 0 {
			why += " (set before it: " + strings.Join(said, "; ") + ")"
		}
		return false, why, nil
	}
	values := map[string]any{}
	for _, kv := range prop.setPairs() { // every pair is checked before any is set
		d, v, why := settingAsked(kv[0], kv[1], scope)
		if why != "" {
			return false, why, nil
		}
		cur, err := e.Settings.Current(d, scope, target)
		if err != nil {
			return false, "", err
		}
		if !prop.has("was."+kv[0]) || settingsreg.TextOf(cur.Value) != prop.str("was."+kv[0]) || settingsreg.TextOf(v) != kv[1] {
			return false, kv[0] + " is not now as the proposal shows it: raise it again", nil
		}
		values[kv[0]] = v
	}
	for _, kv := range prop.setPairs() {
		params := map[string]any{"key": kv[0], "value": values[kv[0]], "request_id": "proposal-" + prop.id() + "-" + kv[0]}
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
			return refused(kv[0] + ": " + re.Message)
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

// doSettings writes a team diff's settings step: an agent's own fields, each only while it stands as the card showed it.
func (e *Env) doSettings(p step) (bool, string, error) {
	agent := p.str("agent")
	r := e.rosterIn(p)
	now, err := fieldTexts(r, e, agent)
	if err != nil {
		return false, "", err
	}
	key, err := paths.AgentKeyIn(p.tx, agent)
	if err != nil {
		return false, "", err
	}
	var said []string
	for _, kv := range p.setPairs() {
		_, v, why := settingAsked(kv[0], kv[1], settingsreg.Agent)
		if why != "" {
			return false, why, nil
		}
		if !p.has("was."+kv[0]) || p.str("was."+kv[0]) != now[kv[0]] {
			return false, kv[0] + " is not now as the proposal shows it: raise it again", nil
		}
		if kv[0] == "model" {
			if _, why, err := e.toolMove(r, agent, v); why != "" || err != nil {
				return false, why, err
			}
		}
		if why, err := r.SetField(agent, kv[0], v); why != "" || err != nil {
			return false, why, err
		}
		if key != "" {
			if err := settingsreg.Record(p.tx, settingsreg.Agent, key, kv[0], p.str("requested_by"), time.Now().Unix()); err != nil {
				return false, "", err
			}
		}
		said = append(said, kv[0]+" "+kv[1])
	}
	if key != "" { // the restart that applies it names the proposer
		if err := db.SetMeta(p.tx, db.SettingsByMeta(key), p.str("requested_by")); err != nil {
			return false, "", err
		}
	}
	return true, "saved: " + strings.Join(said, ", "), nil
}

// stepSettings are a team diff's settings step for agent: its own fields only, each value's text and the text it stands at now (was);
// a pair already so is left out.
func (e *Env) stepSettings(agent string, sets map[string]string) (set, was map[string]string, why string) {
	now, err := fieldTexts(e.roster(), e, agent)
	if err != nil {
		return nil, nil, err.Error()
	}
	set, was = map[string]string{}, map[string]string{}
	for k, text := range sets {
		d, v, why := settingAsked(k, text, settingsreg.Agent)
		switch {
		case why != "":
			return nil, nil, why
		case d.Store() != "field":
			return nil, nil, fmt.Sprintf("a team diff sets an agent's own fields; ask for %s alone: hl propose settings %s=<value> --agent %s", k, k, agent)
		}
		if t := settingsreg.TextOf(v); t != now[k] {
			set[k], was[k] = t, now[k]
		}
	}
	if len(set) == 0 {
		return nil, nil, team.Nothing + ": it is already so"
	}
	return set, was, ""
}

// fieldTexts are the agent's own fields as values' text, read through r.
func fieldTexts(r *team.Roster, e *Env, agent string) (map[string]string, error) {
	form, err := r.SettingsOf(e.DB, agent, "")
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, d := range settingsreg.Defs {
		if d.Store() == "field" && d.Has(settingsreg.Agent) {
			out[d.Key] = settingsreg.TextOf(settingsreg.FieldValue(d, form[d.Key]))
			if form[d.Key] == "default" { // none of its own: no value it could be set to is so
				out[d.Key] = form[d.Key]
			}
		}
	}
	return out, nil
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
	for _, kv := range prop.setPairs() {
		if err := settingsreg.Record(tx, scope, target, kv[0], by, now); err != nil {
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
