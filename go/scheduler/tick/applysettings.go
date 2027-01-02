package tick

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/jsontext"
)

// A running session is never restarted for changed prompt parts (role, standing context, team instructions): claude --resume keeps the
// system prompt its conversation began with, so they are owed until its next fresh start. Changed team rules are told once, in a message.
// A launch flag a person changed (who is kept in db.SettingsByMeta) is applied by a booked switch (sessionstate.BookedSwitch): it waits
// for the turn's end, or for one told to go now stops the turn, then asks for a handoff note and starts fresh. One nobody changed is
// owed like the prompt parts. team.SettingsApplied is the meta key prefix that keeps what a restart was for.

// Part is one named setting a launch reads, in launch order.
type Part struct {
	Name  string
	Value any
}

// SettingsPorts are the foreign calls applying settings makes.
type SettingsPorts interface {
	// FingerprintParts is the settings the next launch would use, in launch order, as the running session is held to them
	// (lifecycle's PartsSince: a part whose text it launched with is unchanged keeps its recorded hash).
	FingerprintParts(agent string) ([]Part, error)
	// CurrentAccount is the account recorded for the agent.
	CurrentAccount(q db.Q, agent string) string
	// RulesNote is the note of a session's changed team rules and the record to keep once it is told.
	RulesNote(agent string, row *db.AgentState) (note, record string, err error)
	// TellRules sends the note as a message and puts record in place of was, both or neither, so a note is sent once.
	TellRules(agent, note, was, record string) error
	// SwitchTarget is the model, effort and tool a switch of these settings takes the agent's session to (team.SwitchTarget).
	SwitchTarget(q db.Q, agent string, names []string) (map[string]string, error)
}

// RulesPart is the one setting a running session is told of rather than restarted for: its team rules (lifecycle's part name).
const RulesPart = "team rules"

// PromptParts are lifecycle.PromptParts: what only a fresh start gives a session.
var PromptParts = []string{db.LaunchedRole, db.LaunchedBase, "team instructions"}

// ApplySettings tells, owes or applies what changed since a session was launched.
type ApplySettings struct{ Ports SettingsPorts }

// Changed is the named settings the running session was launched without, in launch order; nothing for a session that recorded none (a
// launch from before they were kept).
func (a *ApplySettings) Changed(agent string, row *db.AgentState) ([]string, error) {
	old := db.LaunchPartsOf(row.LaunchParts.String)
	if old == nil {
		return nil, nil
	}
	parts, err := a.Ports.FingerprintParts(agent)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, p := range parts {
		was, ok := old[p.Name]
		if !ok {
			continue
		}
		now, err := json.Marshal(p.Value)
		if err != nil {
			return nil, err
		}
		if !sameJSON(was, now) {
			names = append(names, p.Name)
		}
	}
	return names, nil
}

func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	return reflect.DeepEqual(x, y)
}

// Sweep applies changed settings to every agent; one agent's failure is not the tick's.
func (a *ApplySettings) Sweep(t *Tick, now int64) error {
	for _, agent := range t.Host.Agents() {
		if err := guard(func() { a.apply(t, agent, now) }); err != nil {
			t.logf("  %s: applying changed settings failed: %v", agent, err)
			_ = guard(func() { a.release(t, agent) }) // a switch this tick could not carry on holds nothing
		}
	}
	return nil
}

// release puts a booked switch back to waiting, holding nothing that arrives.
func (a *ApplySettings) release(t *Tick, agent string) {
	if booked := must(sessionstate.BookedSwitch(t.Q, agent)); booked != nil {
		check(sessionstate.ReleaseSwitch(t.Q, *booked))
	}
}

// nextStart leaves the settings to the session's next fresh start.
func (a *ApplySettings) nextStart(t *Tick, agent string, names []string, now int64) {
	check(sessionstate.DropSwitch(t.Q, agent))
	check(db.SetSettingsOwed(t.Q, agent, names, now))
}

func (a *ApplySettings) apply(t *Tick, agent string, now int64) {
	row := must(db.GetAgentState(t.Q, agent))
	if row == nil || row.Closed() || !t.Host.SessionAlive(agent) {
		check(sessionstate.DropSwitch(t.Q, agent)) // no session to switch: its next start reads the settings
		return
	}
	busy := t.Host.MidTurn(agent)
	if !busy && row.State != states.Idle && row.State != states.Queued {
		return // neither mid-turn nor at rest (a permission prompt, blocked): asked again once it is one
	}
	names := must(a.Changed(agent, row))
	if i := slices.Index(names, RulesPart); i >= 0 {
		note, record := must2(a.Ports.RulesNote(agent, row))
		if note != "" || record != "" {
			check(a.Ports.TellRules(agent, note, row.LaunchParts.String, record))
		}
		if note != "" {
			t.logf("  %s: told of its changed team rules, not restarted", agent)
		}
		names = slices.Delete(names, i, i+1)
	}
	by, _ := must2(db.Meta(t.Q, db.SettingsByMeta(agent)))
	if !slices.ContainsFunc(names, isFlag) {
		if by != "" { // a writer keeps who with what it writes, in one write: a change of no flag is theirs no longer
			check(db.SetMeta(t.Q, db.SettingsByMeta(agent), ""))
		}
		a.nextStart(t, agent, names, now) // until the session's next fresh start, which reads them
		return
	}
	if by == "" { // nobody's change: a Handline update, or a workspace hold, which applies from the next session
		a.nextStart(t, agent, names, now)
		return
	}
	// What this restart is for, kept: a launch that still disagrees with the flags after it (it has happened with things a launch cannot
	// reproduce) is not restarted again for the same change. The flags alone: a prompt part edited since is no new reason to restart.
	text := a.flagsText(agent)
	if applied, _ := must2(db.Meta(t.Q, team.SettingsApplied+agent)); applied == text {
		a.nextStart(t, agent, names, now) // a launch cannot give it: the next fresh start tries again
		return
	}
	booked := must(sessionstate.BookedSwitch(t.Q, agent))
	if slices.Contains(names, "model") || slices.Contains(names, "effort") {
		if why := t.Lifecycle.ModelRefusal(agent); why != "" { // asked first: the session must not be ended for nothing
			a.fail(t, agent, booked, names, why, now)
			return
		}
	}
	if booked == nil {
		check(sessionstate.BookSwitch(t.Q, agent, by, nil, now))
		if booked = must(sessionstate.BookedSwitch(t.Q, agent)); booked == nil {
			return // another end is under way: its start reads the settings
		}
	}
	check(db.SetSettingsOwed(t.Q, agent, names, now))
	a.carry(t, agent, *booked, names, text, by, now)
}

// fromNote has a restart open a new conversation from the handoff note.
const fromNote = true

// carry takes the booked switch as far as it goes this tick.
func (a *ApplySettings) carry(t *Tick, agent string, booked sessionstate.End, names []string, text, by string, now int64) {
	// One told to go now stops waiting for the turn at its deadline, and closes the session as a forced restart does.
	toldNow := booked.Deadline > 0
	overdue := toldNow && now >= booked.Deadline
	resting := !t.Host.MidTurn(agent) && t.Delivery.SessionPresent(agent) && t.Host.SessionIdle(agent)
	// A stopped turn's subagents are not waited for: a person's restart ends them.
	if !overdue && (!resting || booked.Step == "waiting_turn" && t.Delivery.SubagentWait(agent, now) != "") {
		return
	}
	st := t.Usage.ReadForAgent(agent, a.Ports.CurrentAccount(t.Q, agent))
	if st.SessionID == "" {
		// A Chat session opens its conversation with the first message, so until one arrives it has no id: waiting for it would hold
		// that message back for good. The settings wait for the next fresh start instead.
		a.nextStart(t, agent, names, now)
		return
	}
	if why := t.Lifecycle.CannotStart(agent); !why.None() { // asked before the note, which would be written for nothing
		check(sessionstate.ReleaseSwitch(t.Q, booked))
		t.sayOnce("settings:"+agent, fmt.Sprintf("  %s: changed settings (%s) not applied yet - %s", agent, strings.Join(names, ", "), why.Clause()))
		return
	}
	if booked.Step != "saving_note" {
		next := must(sessionstate.AdvanceEnd(t.Q, booked, "saving_note", now, max(booked.Deadline, 0), nil, nil))
		if next == nil {
			return // a person cancelled it, or another end took it
		}
		booked = *next
	}
	// A new conversation starts from the handoff: the agent is asked for its note first, as before any other fresh start, and the
	// restart waits for it (for at most handoff.AskWaitS). A session never prompted has nothing to hand off.
	if !must(db.NeverPrompted(t.Q, agent, st.SessionID)) && t.Handoff.NoteHold(t.Q, agent, now) {
		t.logf("  %s: changed settings (%s) wait for its handoff note before a new conversation", agent, strings.Join(names, ", "))
		return
	}
	var ok bool
	var said string
	if toldNow {
		ok, said = t.Lifecycle.RestartNow(t.Q, agent, st, by, names, CauseSettings)
	} else {
		ok, said = t.Lifecycle.RestartAgent(t.Q, agent, st, by, names, CauseSettings, fromNote)
	}
	if !ok {
		check(sessionstate.ReleaseSwitch(t.Q, booked)) // a restart that failed holds nothing; the next tick tries again
		t.sayOnce("settings:"+agent, fmt.Sprintf("  %s: changed settings (%s) not applied yet - %s", agent, strings.Join(names, ", "), said))
		return
	}
	check(db.SetMeta(t.Q, team.SettingsApplied+agent, text))
	check(db.SetSettingsOwed(t.Q, agent, nil, 0))
	// A change written while the restart was starting is not what it applied: who made it stays, so the next tick restarts for it.
	// The flags tell it, not who: the same person changing the model twice writes the same name.
	if a.flagsText(agent) == text {
		check(db.SetMeta(t.Q, db.SettingsByMeta(agent), ""))
	}
	t.logf("  %s: restarted to apply changed settings (%s), as a new conversation", agent, strings.Join(names, ", "))
}

// fail records a switch that cannot happen, for the screens until it is dismissed or tried again, and puts the earlier settings back.
func (a *ApplySettings) fail(t *Tick, agent string, booked *sessionstate.End, names []string, why string, now int64) {
	facts := map[string]any{}
	for key, value := range must(a.Ports.SwitchTarget(t.Q, agent, names)) {
		facts[key] = value
	}
	if booked != nil && !must(sessionstate.DeleteEnd(t.Q, *booked)) {
		return // changed under us: the next tick judges what is there now
	}
	check(actions.DismissFailures(t.Q, actions.KindSettingSwitch, agent, now))
	record, _ := must2(actions.Begin(t.Q, actions.KindSettingSwitch, agent, "", "waiting", facts, now))
	must(actions.End(t.Q, record.ID, actions.Failed, why, now))
	if booked == nil || booked.Applied == "" { // nothing was put back: asked again every tick otherwise
		check(db.SetMeta(t.Q, db.SettingsByMeta(agent), ""))
	}
	check(db.SetSettingsOwed(t.Q, agent, names, now))
	t.logf("  %s: changed settings (%s) not applied - %s", agent, strings.Join(names, ", "), why)
}

func isFlag(name string) bool { return !slices.Contains(PromptParts, name) && name != RulesPart }

// flagsText is the launch flags the agent is configured with, as one comparable text.
func (a *ApplySettings) flagsText(agent string) string {
	obj := map[string]any{}
	for _, p := range must(a.Ports.FingerprintParts(agent)) {
		if isFlag(p.Name) {
			obj[p.Name] = p.Value
		}
	}
	const sortKeys, ensureASCII = true, true
	return jsontext.Spaced(obj, sortKeys, ensureASCII)
}
