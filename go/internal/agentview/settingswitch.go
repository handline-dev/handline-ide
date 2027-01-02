package agentview

import (
	"encoding/json"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
)

// settingSwitchView is AgentView.setting_switch: the switch of model, effort or tool that waits or runs, or the one that did not
// happen until it is dismissed or tried again; nil for none.
func (e *Env) settingSwitchView(agent string) (any, error) {
	booked, err := sessionstate.BookedSwitch(e.Q, agent)
	if err != nil {
		return nil, err
	}
	if booked != nil {
		step := map[string]string{"waiting_turn": "waiting", "stopping_turn": "stopping", "saving_note": "handoff"}[booked.Step]
		return e.switchTo(agent, step, booked.Began, nil)
	}
	end, err := sessionstate.CurrentEnd(e.Q, agent)
	if err != nil {
		return nil, err
	}
	if end != nil && end.Why == sessionstate.SettingsWhy {
		var restart struct {
			Applying []string `json:"applying"`
		}
		if end.Start != "" {
			if err := json.Unmarshal([]byte(end.Start), &restart); err != nil {
				return nil, err
			}
		}
		return e.switchTo(agent, "starting", end.Began, restart.Applying)
	}
	last, found, err := actions.Last(e.Q, actions.KindSettingSwitch, agent)
	if err != nil || !found || last.State != actions.Failed {
		return nil, err
	}
	v := map[string]any{"step": "failed", "since": stamp(last.EndedAt), "action": last.ID, "why": last.Said}
	for key, value := range last.Facts {
		v[key] = value
	}
	return v, nil
}

// switchTo is a switch under way at step, nil when it changes none of model, effort and tool.
func (e *Env) switchTo(agent, step string, since int64, names []string) (any, error) {
	target, err := team.SwitchTarget(e.Q, e.Home, agent, names)
	if err != nil || len(target) == 0 {
		return nil, err
	}
	v := map[string]any{"step": step, "since": stamp(since)}
	for key, value := range target {
		v[key] = value
	}
	return v, nil
}
