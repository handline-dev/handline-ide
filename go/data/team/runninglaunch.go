package team

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// RunningLaunch is the model and effort the agent's running session was launched with, from its launch record, and when.
type RunningLaunch struct {
	Model, Effort string
	ModelID       string // the model as its tool's list had it at the launch ("claude:claude-opus-5-5")
	At            int64
}

// RunningLaunchOf is what the agent's running session was launched with, nil for an agent with no open session or a record from before
// the settings' values were kept.
func RunningLaunchOf(q db.Q, agent string) (*RunningLaunch, error) {
	row, err := db.GetAgentState(q, agent)
	if err != nil || row == nil || row.Closed() {
		return nil, err
	}
	rec := db.LaunchPartsOf(row.LaunchParts.String)
	var values map[string]string
	if rec == nil || json.Unmarshal(rec["values"], &values) != nil {
		return nil, nil
	}
	r := &RunningLaunch{Model: values["model"], Effort: values["effort"]}
	_ = json.Unmarshal(rec["model_id"], &r.ModelID)
	var at float64
	if json.Unmarshal(rec["launched_at"], &at) == nil {
		r.At = int64(at)
	}
	return r, nil
}

// Differs is whether the session runs on something other than value for key ("model" or "effort"); a model named by its id or its
// family is the same model.
func (r *RunningLaunch) Differs(key, value string) bool {
	switch key {
	case "model":
		return value != r.Model && (r.ModelID == "" || !strings.HasSuffix(r.ModelID, ":"+value))
	case "effort":
		return value != r.Effort
	}
	return false
}

// Of is the session's value for key, "default" when the launch named none.
func (r *RunningLaunch) Of(key string) string {
	v := r.Model
	if key == "effort" {
		v = r.Effort
	}
	if v == "" {
		return "default"
	}
	return v
}

// The two times a changed setting reaches a running session (Switch's values).
const (
	SwitchTurnEnd  = "turn_end"   // a restart when its turn ends, after its handoff note
	SwitchNextOpen = "next_start" // its next fresh start
)

// SwitchOf is when a changed model or effort reaches the session: at its turn's end while a switch is booked or nothing is owed yet, at
// its next fresh start once what is owed has no switch booked.
func SwitchOf(q db.Q, agent string) (string, error) {
	booked, err := sessionstate.BookedSwitch(q, agent)
	if err != nil || booked != nil {
		return SwitchTurnEnd, err
	}
	o, err := db.GetSettingsOwed(q, agent)
	if err != nil || o != nil {
		return SwitchNextOpen, err
	}
	return SwitchTurnEnd, nil
}

// SwitchTarget is what a switch takes the agent's session to: the configured model, effort and tool that differ from what it was
// launched with, "default" for one set to none. With no open session the ones named are answered.
func SwitchTarget(q db.Q, home, agent string, names []string) (map[string]string, error) {
	running, err := RunningLaunchOf(q, agent)
	if err != nil {
		return nil, err
	}
	cfg, err := NewRosterOn(q, home).Read(agent)
	if unknown := (*NotRegistered)(nil); errors.As(err, &unknown) {
		return nil, nil // an agent taken off the team switches to nothing
	} else if err != nil {
		return nil, err
	}
	tool, model, effort := Parts(cfg)
	out := map[string]string{}
	for key, value := range map[string]string{"model": model, "effort": effort} {
		if running == nil && !slices.Contains(names, key) || running != nil && !running.Differs(key, value) {
			continue
		}
		if value == "" {
			value = "default"
		}
		out[key] = value
	}
	if running != nil {
		if was, _, ok := strings.Cut(running.ModelID, ":"); ok && was != tool && out["model"] != "" {
			out["tool"] = tool
		}
	}
	return out, nil
}

// OwesSetting is whether the agent owes key (a settings name) to its running session.
func OwesSetting(q db.Q, agent, key string) (bool, error) {
	o, err := db.GetSettingsOwed(q, agent)
	return o != nil && slices.Contains(o.Settings, key), err
}
