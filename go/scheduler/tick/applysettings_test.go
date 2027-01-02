package tick

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
)

type settingsPorts struct {
	parts   []Part
	account string
	note    string
	told    *[]string
	kept    *[]string
	tellErr error
}

func (s settingsPorts) FingerprintParts(string) ([]Part, error) { return s.parts, nil }
func (s settingsPorts) CurrentAccount(db.Q, string) string      { return s.account }
func (s settingsPorts) RulesNote(string, *db.AgentState) (string, string, error) {
	return s.note, "record", nil
}
func (s settingsPorts) TellRules(agent, note, _, record string) error {
	if s.tellErr != nil {
		return s.tellErr
	}
	if note != "" {
		*s.told = append(*s.told, agent+": "+note)
	}
	*s.kept = append(*s.kept, agent+": "+record)
	return nil
}

func (s settingsPorts) SwitchTarget(db.Q, string, []string) (map[string]string, error) {
	return map[string]string{"model": "opus"}, nil
}

// settled is a world whose agent "a" is open and idle, launched with the model "sonnet" and now configured for "opus".
func settled(t *testing.T) (*Tick, *world, *ApplySettings) {
	tk, w := newWorld(t)
	setState(t, tk, "a", states.Idle, 0)
	if _, err := tk.Q.Exec(`UPDATE agent_state SET launch_parts = '{"model": "sonnet", "effort": 3, "build": "b1"}' WHERE agent = 'a'`); err != nil {
		t.Fatal(err)
	}
	w.idle, w.restartOK = true, true
	w.status = Status{SessionID: "s1"}
	return tk, w, &ApplySettings{Ports: settingsPorts{parts: []Part{{"model", "opus"}, {"effort", float64(3)}}, account: "acct"}}
}

// byPerson keeps that a person made agent a's newest settings change, as setting.set and an approved proposal do.
func byPerson(t *testing.T, tk *Tick) {
	t.Helper()
	if err := db.SetMeta(tk.Q, db.SettingsByMeta("a"), actor.OwnerKey); err != nil {
		t.Fatal(err)
	}
}

// A person's change of no launch flag (a prompt part, or a setting no launch reads) leaves no name behind for a later Handline change.
func TestWhoChangedIsDroppedWhenNoFlagChanged(t *testing.T) {
	tk, w, a := settled(t)
	if _, err := tk.Q.Exec(`UPDATE agent_state SET launch_parts = '{"model": "opus", "role": "r1", "build": "b1"}' WHERE agent = 'a'`); err != nil {
		t.Fatal(err)
	}
	a.Ports = settingsPorts{parts: []Part{{"model", "opus"}, {"role", "r2"}}, account: "acct"}
	byPerson(t, tk)
	a.Sweep(tk, 10_000)
	if v, _, _ := db.Meta(tk.Q, db.SettingsByMeta("a")); v != "" || w.did("restart") {
		t.Fatalf("who changed outlived a change of no flag: %q %v", v, w.calls)
	}
	// a Handline update moving a flag afterwards is owed, not restarted in the person's name
	a.Ports = settingsPorts{parts: []Part{{"model", "sonnet"}, {"role", "r2"}}, account: "acct"}
	a.Sweep(tk, 10_030)
	if w.did("restart") {
		t.Fatalf("restarted in a stale name: %v", w.calls)
	}
}

// A launch flag nobody changed (a Handline update, a workspace hold) restarts nothing: it is owed until the next fresh start.
func TestAFlagNobodyChangedIsOwedNotApplied(t *testing.T) {
	tk, w, a := settled(t)
	a.Sweep(tk, 10_000)
	if w.did("restart") {
		t.Fatalf("restarted for a change no person made: %v", w.calls)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o == nil || strings.Join(o.Settings, ",") != "model" || o.Since != 10_000 {
		t.Fatalf("not owed: %+v", o)
	}
}

// A prompt part (the role, the standing context, the team instructions) never restarts a session, even a person's change: a resume
// would not give it, and a fresh start costs the cache. It is owed until the next fresh start.
func TestAPromptPartChangeIsOwedEvenWhenAPersonMadeIt(t *testing.T) {
	tk, w, a := settled(t)
	if _, err := tk.Q.Exec(`UPDATE agent_state SET launch_parts = '{"model": "opus", "role": "r1", "team instructions": "t1"}' WHERE agent = 'a'`); err != nil {
		t.Fatal(err)
	}
	a.Ports = settingsPorts{parts: []Part{{"model", "opus"}, {"role", "r2"}, {"team instructions", "t1"}}, account: "acct"}
	byPerson(t, tk)
	a.Sweep(tk, 10_000)
	if w.did("restart") || w.hold {
		t.Fatalf("restarted for a prompt part: %v", w.calls)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o == nil || strings.Join(o.Settings, ",") != "role" {
		t.Fatalf("not owed: %+v", o)
	}
	// once a fresh launch carries it, nothing is owed
	if _, err := tk.Q.Exec(`UPDATE agent_state SET launch_parts = '{"model": "opus", "role": "r2", "team instructions": "t1"}' WHERE agent = 'a'`); err != nil {
		t.Fatal(err)
	}
	a.Sweep(tk, 10_030)
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o != nil {
		t.Fatalf("still owed after the fresh launch: %+v", o)
	}
}

// A second change the same person makes while the restart for the first is starting keeps its restart: the first restart's end does
// not take it for nobody's.
func TestAChangeWrittenDuringTheRestartKeepsItsOwnRestart(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.onRestart = func() {
		a.Ports = settingsPorts{parts: []Part{{"model", "haiku"}, {"effort", float64(3)}}, account: "acct"}
		byPerson(t, tk)
	}
	if err := a.Sweep(tk, 10_000); err != nil {
		t.Fatal(err)
	}
	w.onRestart = nil
	if v, _, _ := db.Meta(tk.Q, db.SettingsByMeta("a")); v != actor.OwnerKey {
		t.Fatalf("who made the second change was cleared: %q", v)
	}
	w.calls = nil
	if err := a.Sweep(tk, 10_030); err != nil {
		t.Fatal(err)
	}
	if !w.did("restart fresh a by " + actor.OwnerKey + " for model (settings_applied)") {
		t.Fatalf("the second change was not restarted for: %v", w.calls)
	}
	if v, _, _ := db.Meta(tk.Q, db.SettingsByMeta("a")); v != "" {
		t.Fatalf("who asked outlived the restart that applied it: %q", v)
	}
}

// A person's flag change is applied at an idle moment as a handoff note and a new conversation, in their name, once; what it was for
// is kept, so a launch that still disagrees is not restarted again for the same change.
func TestAPersonsFlagChangeStartsFreshFromTheHandoffNoteOnce(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.hold = true
	a.Sweep(tk, 10_000)
	if w.did("restart") || !w.logged("wait for its handoff note") {
		t.Fatalf("restarted before the note: %v %v", w.calls, w.logs)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o == nil {
		t.Fatal("the held restart is not shown as owed")
	}
	w.hold = false
	a.Sweep(tk, 10_030)
	if !w.did("restart fresh a by "+actor.OwnerKey+" for model (settings_applied)") || !w.logged("as a new conversation") {
		t.Fatalf("%v %v", w.calls, w.logs)
	}
	if v, _, _ := db.Meta(tk.Q, db.SettingsByMeta("a")); v != "" {
		t.Fatalf("who asked outlived the restart: %q", v)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o != nil {
		t.Fatalf("owed after its restart: %+v", o)
	}
	w.calls = nil
	byPerson(t, tk)
	a.Sweep(tk, 10_060)
	if w.did("restart") {
		t.Fatalf("restarted twice for one change: %v", w.calls)
	}
	// a prompt part edited while the same flag still disagrees is no new reason to restart
	a.Ports = settingsPorts{parts: []Part{{"model", "opus"}, {"effort", float64(3)}, {"role", "r2"}}, account: "acct"}
	byPerson(t, tk)
	a.Sweep(tk, 10_090)
	if w.did("restart") {
		t.Fatalf("restarted for a prompt part beside a flag a launch cannot give: %v", w.calls)
	}
}

// A person's change made mid-turn is owed, for the agent view to say the restart waits for the turn; the restart clears it.
func TestAPersonsChangeMadeMidTurnIsOwedUntilItsRestart(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	setState(t, tk, "a", states.Running, 0)
	a.Sweep(tk, 10_000)
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o == nil || o.Since != 10_000 || strings.Join(o.Settings, ",") != "model" || w.did("restart") {
		t.Fatalf("%+v %v", o, w.calls)
	}
	setState(t, tk, "a", states.Idle, 0)
	a.Sweep(tk, 10_030)
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o != nil || !w.did("restart fresh a") {
		t.Fatalf("%+v %v", o, w.calls)
	}
}

func TestAChangedSettingWaitsForAnIdleMomentAndAnOpenRunnableSession(t *testing.T) {
	cases := map[string]func(tk *Tick, w *world){
		"mid-turn or an open prompt": func(tk *Tick, w *world) { w.idle = false },
		"no session to restart":      func(tk *Tick, w *world) { w.alive["a"] = false },
		"session not present":        func(tk *Tick, w *world) { w.present = false },
		"running":                    func(tk *Tick, w *world) { setState(t, tk, "a", states.Running, 0) },
		"parked":                     func(tk *Tick, w *world) { setState(t, tk, "a", states.Parked, 20_000) },
		"closed":                     func(tk *Tick, w *world) { sessiontest.Close(tk.Q, "a", "s1") },
		"no session id to resume":    func(tk *Tick, w *world) { w.status.SessionID = "" },
	}
	for name, mutate := range cases {
		tk, w, a := settled(t)
		byPerson(t, tk)
		mutate(tk, w)
		a.Sweep(tk, 10_000)
		if w.did("restart") {
			t.Errorf("%s: restarted", name)
		}
	}
	// A launch that recorded no parts (from before they were kept) is not restarted.
	tk, w, a := settled(t)
	byPerson(t, tk)
	tk.Q.Exec(`UPDATE agent_state SET launch_parts = NULL WHERE agent = 'a'`)
	a.Sweep(tk, 10_000)
	if w.did("restart") {
		t.Error("a launch with no recorded parts was restarted")
	}
}

// The agent's machine could start no new session: the change waits without its note being asked, and the log says so once.
func TestAChangedSettingWaitsWhileItsMachineCanStartNoSession(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.cannotStart = "Mac mini is offline"
	check(a.Sweep(tk, 10_000))
	check(a.Sweep(tk, 10_030))
	said := 0
	for _, l := range w.logs {
		if strings.Contains(l, "not applied yet - Mac mini is offline") {
			said++
		}
	}
	if said != 1 || w.did("restart") {
		t.Fatalf("said %d times: %v %v", said, w.logs, w.calls)
	}
	w.cannotStart, w.restartOK = "", true
	check(a.Sweep(tk, 10_060))
	if !w.did("restart") {
		t.Fatal("not applied once its machine could")
	}
}

func TestARestartThatDidNotHappenIsLoggedAndTriedAgainNextTick(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.restartOK, w.restartSaid = false, "mid-turn"
	a.Sweep(tk, 10_000)
	if !w.logged("changed settings (model) not applied yet - mid-turn") {
		t.Fatalf("%v", w.logs)
	}
	if v, _, _ := db.Meta(tk.Q, team.SettingsApplied+"a"); v != "" {
		t.Fatalf("a restart that failed was remembered as applied: %q", v)
	}
	w.restartOK = true
	a.Sweep(tk, 10_030)
	if v, _, _ := db.Meta(tk.Q, team.SettingsApplied+"a"); v == "" {
		t.Fatal("the next tick did not apply it")
	}
}

func TestOneAgentsFailureApplyingSettingsDoesNotStopTheSweep(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.agents = []string{"b", "a"} // b has no row at all
	a.Ports = failingFor{settingsPorts: a.Ports.(settingsPorts), bad: "b"}
	a.Sweep(tk, 10_000)
	if !w.did("restart fresh a") {
		t.Fatalf("%v %v", w.calls, w.logs)
	}
}

type failingFor struct {
	settingsPorts
	bad string
}

func (f failingFor) FingerprintParts(agent string) ([]Part, error) {
	if agent == f.bad {
		panic("agent.yaml unreadable")
	}
	return f.settingsPorts.FingerprintParts(agent)
}

// A change of the team rules is told to the session at its next turn, never restarted for, also beside another change.
func TestATeamRulesChangeAloneIsToldNotRestarted(t *testing.T) {
	tk, w, a := settled(t)
	if _, err := tk.Q.Exec(`UPDATE agent_state SET launch_parts = '{"model": "opus", "team rules": "r1"}' WHERE agent = 'a'`); err != nil {
		t.Fatal(err)
	}
	var told, kept []string
	// A tell that fails keeps nothing, so the next tick tells again.
	a.Ports = settingsPorts{parts: []Part{{"model", "opus"}, {RulesPart, "r2"}}, note: "Added:\n+ be brief", told: &told, kept: &kept,
		tellErr: errors.New("no room")}
	a.Sweep(tk, 9_990)
	if len(kept) != 0 {
		t.Fatalf("kept as told when the tell failed: %v", kept)
	}
	a.Ports = settingsPorts{parts: []Part{{"model", "opus"}, {RulesPart, "r2"}}, note: "Added:\n+ be brief", told: &told, kept: &kept}
	a.Sweep(tk, 10_000)
	if w.did("restart") || len(told) != 1 || told[0] != "a: Added:\n+ be brief" || len(kept) != 1 {
		t.Fatalf("%v %v %v", w.calls, told, kept)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o != nil {
		t.Fatalf("a told change is owed: %+v", o)
	}
	// with a flag that changed too, the rules are still told, and the flag is owed
	a.Ports = settingsPorts{parts: []Part{{"model", "sonnet"}, {RulesPart, "r3"}}, note: "Added:\n+ be kind", told: &told, kept: &kept}
	a.Sweep(tk, 10_030)
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); w.did("restart") || len(told) != 2 || o == nil || strings.Join(o.Settings, ",") != "model" {
		t.Fatalf("%v %v %+v", w.calls, told, o)
	}
}

// startedAs records session s1's start as its hook says it, source startup for a new conversation or resume.
func startedAs(t *testing.T, tk *Tick, source string) {
	t.Helper()
	if _, err := db.AddEvent(tk.Q, "a", "SessionStart", db.KV{K: "session_id", V: "s1"}, db.KV{K: "source", V: source}); err != nil {
		t.Fatal(err)
	}
}

func prompted(t *testing.T, tk *Tick) {
	t.Helper()
	if _, err := db.AddEvent(tk.Q, "a", "UserPromptSubmit", db.KV{K: "session_id", V: "s1"}); err != nil {
		t.Fatal(err)
	}
}

// A session never prompted has no conversation to hand off: a person's change starts it again at once, with no note asked and no wait
// shown; once it has had a prompt, or when it resumed a conversation, the note comes first as before.
func TestAnUnpromptedSessionTakesAChangeAtOnceWithoutAHandoff(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	startedAs(t, tk, "startup")
	w.hold = true
	_ = a.Sweep(tk, 10_000)
	if !w.did("restart fresh a by "+actor.OwnerKey+" for model (settings_applied)") || w.logged("handoff note") {
		t.Fatalf("%v %v", w.calls, w.logs)
	}
	if o, _ := db.GetSettingsOwed(tk.Q, "a"); o != nil {
		t.Fatalf("an unprompted restart was shown waiting: %+v", o)
	}
	for name, mutate := range map[string]func(tk *Tick){
		"prompted":          func(tk *Tick) { startedAs(t, tk, "startup"); prompted(t, tk) },
		"prompt hook first": func(tk *Tick) { prompted(t, tk); startedAs(t, tk, "startup") },
		"resumed":           func(tk *Tick) { startedAs(t, tk, "resume") },
	} {
		tk, w, a := settled(t)
		byPerson(t, tk)
		mutate(tk)
		w.hold = true
		_ = a.Sweep(tk, 10_000)
		if w.did("restart") || !w.logged("wait for its handoff note") {
			t.Errorf("%s: %v %v", name, w.calls, w.logs)
		}
	}
}

// An unprompted session that cannot restart yet (mid-turn, or a restart that did not happen) is shown waiting like any other.
func TestAnUnpromptedSessionNotRestartedIsShownWaiting(t *testing.T) {
	for name, mutate := range map[string]func(tk *Tick, w *world){
		"not idle":       func(tk *Tick, w *world) { w.idle = false },
		"restart failed": func(tk *Tick, w *world) { w.restartOK, w.restartSaid = false, "mid-turn" },
	} {
		tk, w, a := settled(t)
		byPerson(t, tk)
		startedAs(t, tk, "clear")
		mutate(tk, w)
		_ = a.Sweep(tk, 10_000)
		if o, _ := db.GetSettingsOwed(tk.Q, "a"); o == nil {
			t.Errorf("%s: not shown waiting", name)
		}
	}
}

// A restart that waits for the turn to end holds what arrives; one that cannot go, did not happen, or has no session left holds nothing.
func TestARestartThatCannotGoHoldsNoMessages(t *testing.T) {
	held := func(tk *Tick) bool {
		h, err := db.RestartHeld(tk.Q, "a", db.Now())
		check(err)
		return h
	}
	for name, mutate := range map[string]func(tk *Tick, w *world){
		"mid-turn":                     nil,
		"cannot start":                 func(tk *Tick, w *world) { w.idle, w.cannotStart = true, "Mac mini is offline" },
		"restart failed":               func(tk *Tick, w *world) { w.idle, w.restartOK, w.restartSaid = true, false, "busy" },
		"neither mid-turn nor at rest": func(tk *Tick, w *world) { setState(t, tk, "a", states.Parked, 0) },
		"session gone":                 func(tk *Tick, w *world) { w.alive["a"] = false },
		"no session id yet":            func(tk *Tick, w *world) { w.idle, w.status.SessionID = true, "" },
	} {
		tk, w, a := settled(t)
		byPerson(t, tk)
		setState(t, tk, "a", states.Running, 0)
		check(a.Sweep(tk, 10_000))
		if !held(tk) {
			t.Fatalf("%s: a restart waiting for the turn held nothing", name)
		}
		if mutate == nil {
			continue
		}
		setState(t, tk, "a", states.Idle, 0)
		mutate(tk, w)
		check(a.Sweep(tk, 10_030))
		if held(tk) {
			t.Errorf("%s: still holds messages", name)
		}
	}
}
