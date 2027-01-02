package tick

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
)

const midTurn, atTurnEnd = true, false

func bookedStep(t *testing.T, tk *Tick) string {
	t.Helper()
	booked, err := sessionstate.BookedSwitch(tk.Q, "a")
	check(err)
	if booked == nil {
		return ""
	}
	return booked.Step
}

// A switch waits for the turn, its subagents and a prompt on the screen; one change made while it waits is the same switch.
func TestASwitchWaitsForTheTurnAndEverythingInIt(t *testing.T) {
	for name, mutate := range map[string]func(tk *Tick, w *world){
		"mid-turn":          func(tk *Tick, w *world) { setState(t, tk, "a", states.Running, 0); w.idle = false },
		"subagents running": func(_ *Tick, w *world) { w.subagents = "1 subagent" },
		"permission prompt": func(_ *Tick, w *world) { w.idle = false },
	} {
		tk, w, a := settled(t)
		byPerson(t, tk)
		mutate(tk, w)
		check(a.Sweep(tk, 10_000))
		byPerson(t, tk)
		check(a.Sweep(tk, 10_030))
		if w.did("restart") || bookedStep(t, tk) != "waiting_turn" {
			t.Errorf("%s: %q %v", name, bookedStep(t, tk), w.calls)
		}
		setState(t, tk, "a", states.Idle, 0)
		w.idle, w.subagents = true, ""
		check(a.Sweep(tk, 10_060))
		if !w.did("restart fresh a") || len(w.calls) != 1 {
			t.Errorf("%s: after it ended %v", name, w.calls)
		}
	}
}

func TestAChangePutBackWhileItWaitsRestartsNothing(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.idle = false
	check(a.Sweep(tk, 10_000))
	a.Ports = settingsPorts{parts: []Part{{"model", "sonnet"}, {"effort", float64(3)}}, account: "acct"}
	byPerson(t, tk)
	w.idle = true
	check(a.Sweep(tk, 10_030))
	if w.did("restart") || bookedStep(t, tk) != "" {
		t.Fatalf("%q %v", bookedStep(t, tk), w.calls)
	}
}

func TestAnotherModelPickedWhileItWaitsIsTheOneRestartedFor(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.idle = false
	check(a.Sweep(tk, 10_000))
	a.Ports = settingsPorts{parts: []Part{{"model", "haiku"}, {"effort", float64(3)}}, account: "acct"}
	byPerson(t, tk)
	check(a.Sweep(tk, 10_030))
	if len(w.calls) != 0 || bookedStep(t, tk) != "waiting_turn" {
		t.Fatalf("restarted before the turn ended: %q %v", bookedStep(t, tk), w.calls)
	}
	w.idle = true
	check(a.Sweep(tk, 10_060))
	check(a.Sweep(tk, 10_090))
	applied, _, err := db.Meta(tk.Q, team.SettingsApplied+"a")
	check(err)
	if len(w.calls) != 1 || !w.did("restart fresh a") || !strings.Contains(applied, "haiku") {
		t.Fatalf("%q %v", applied, w.calls)
	}
}

// A model no account here can run never ends the session; the switch is kept as failed, once.
func TestAModelRefusedHereEndsNoSession(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	w.refusal = "acct does not have opus"
	check(a.Sweep(tk, 10_000))
	check(a.Sweep(tk, 10_030))
	last, found, err := actions.Last(tk.Q, actions.KindSettingSwitch, "a")
	check(err)
	if w.did("restart") || bookedStep(t, tk) != "" || !found || last.State != actions.Failed || last.Said != w.refusal {
		t.Fatalf("%q %v %+v", bookedStep(t, tk), w.calls, last)
	}
}

// Every step is kept in the database, so a daemon started again goes on from it.
func TestASwitchGoesOnAfterADaemonRestartAtEachStep(t *testing.T) {
	for _, step := range []string{"waiting_turn", "stopping_turn", "saving_note"} {
		tk, w, a := settled(t)
		byPerson(t, tk)
		check(sessionstate.BookSwitch(tk.Q, "a", actor.OwnerKey, nil, 10_000))
		booked, err := sessionstate.BookedSwitch(tk.Q, "a")
		check(err)
		if step != "waiting_turn" {
			if _, err := sessionstate.AdvanceEnd(tk.Q, *booked, step, 10_000, 0, nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		again := &ApplySettings{Ports: a.Ports}
		check(again.Sweep(tk, 10_030))
		if !w.did("restart fresh a") {
			t.Errorf("%s: %v %v", step, w.calls, w.logs)
		}
	}
}

func TestSwitchNowStopsTheTurnAndIsTooLateToCancel(t *testing.T) {
	tk, w, a := settled(t)
	byPerson(t, tk)
	setState(t, tk, "a", states.Running, 0)
	w.idle = false
	check(a.Sweep(tk, 10_000))
	stops := 0
	ok, said, err := SwitchNow(tk.Q, "a", actor.OwnerKey, midTurn, func() error { stops++; return nil }, 10_010)
	if !ok || err != nil || stops != 1 || bookedStep(t, tk) != "stopping_turn" {
		t.Fatalf("%v %q %v %d %q", ok, said, err, stops, bookedStep(t, tk))
	}
	if ok, said, err := CancelSwitch(tk.Q, "a"); ok || err != nil || said == "" {
		t.Fatalf("cancelled a turn being stopped: %v %q %v", ok, said, err)
	}
	// a turn that does not stop is closed once the wait is over
	check(a.Sweep(tk, 10_010+db.NoteWaitStaleS))
	if !w.did("restart now a") {
		t.Fatalf("%v %v", w.calls, w.logs)
	}
}

func TestAStopThatFailsLeavesTheSwitchForTheTurnsEnd(t *testing.T) {
	tk, w, _ := settled(t)
	setState(t, tk, "a", states.Running, 0)
	w.idle = false
	check(sessionstate.BookSwitch(tk.Q, "a", actor.OwnerKey, nil, 10_000))
	ok, _, err := SwitchNow(tk.Q, "a", actor.OwnerKey, midTurn, func() error { return errors.New("no terminal") }, 10_010)
	if !ok || err != nil || bookedStep(t, tk) != "waiting_turn" {
		t.Fatalf("%v %v %q", ok, err, bookedStep(t, tk))
	}
	if ok, said, err := CancelSwitch(tk.Q, "a"); !ok || err != nil || bookedStep(t, tk) != "" {
		t.Fatalf("%v %q %v", ok, said, err)
	}
}

// A move, a stop or any other end asked for takes a waiting switch's place: the fresh start after it reads the settings.
func TestAnotherEndTakesAWaitingSwitchsPlace(t *testing.T) {
	tk, _, _ := settled(t)
	check(sessionstate.BookSwitch(tk.Q, "a", actor.OwnerKey, nil, 10_000))
	if _, _, err := sessionstate.AskEnd(tk.Q, sessionstate.End{Agent: "a", ID: "move", Step: "waiting_turn", StepAt: 10_010, Why: "move", AskedBy: actor.OwnerKey, Next: "fresh"}, atTurnEnd); err != nil {
		t.Fatal(err)
	}
	current, err := sessionstate.CurrentEnd(tk.Q, "a")
	check(err)
	if bookedStep(t, tk) != "" || current == nil || current.Why != "move" {
		t.Fatalf("%q %+v", bookedStep(t, tk), current)
	}
}

// Cancelling puts back what it kept and leaves who changed, for another setting of theirs; one that kept nothing says it waits.
func TestCancelKeepsWhoChangedOnlyBesideAnUndo(t *testing.T) {
	for applied, who := range map[string]string{"": "", "[]": actor.OwnerKey} {
		tk, _, _ := settled(t)
		byPerson(t, tk)
		check(sessionstate.BookSwitch(tk.Q, "a", actor.OwnerKey, nil, 10_000))
		_, err := tk.Q.Exec("UPDATE session_ends SET applied = ?", applied)
		check(err)
		if ok, said, err := CancelSwitch(tk.Q, "a"); !ok || err != nil {
			t.Fatal(said, err)
		}
		if by, _, _ := db.Meta(tk.Q, db.SettingsByMeta("a")); by != who {
			t.Errorf("applied %q: who changed is %q", applied, by)
		}
	}
}
