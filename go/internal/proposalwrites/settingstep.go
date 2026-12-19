package proposalwrites

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
)

// A settings step of a team diff names an agent's own fields, which it writes in the diff's transaction.

// doSettings writes a team diff's settings step: an agent's own fields, each only while it stands as the card showed it, written as
// setting.set writes them, in the diff's transaction.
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
		text, why, err := e.fieldWrite(r, p.tx, agent, key, kv[0], v, p.str("requested_by"))
		if why != "" || err != nil {
			return false, why, err
		}
		said = append(said, text)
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
			return nil, nil, fmt.Sprintf("a bundle sets an agent's own fields; ask for %s alone: hl propose settings %s=<value> --agent %s", k, k, agent)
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
