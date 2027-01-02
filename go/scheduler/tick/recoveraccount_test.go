package tick

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/states/statestest"
)

const (
	accountHeld = true
	turnFailed  = false
)

func TestAnotherLoginRecoversOneAgentAtATimeWhileTheOldAccountStaysBlocked(t *testing.T) {
	tk, w, _ := loginWorld(t, accountHeld, turnFailed)
	for _, agent := range []string{"a", "b"} {
		if err := db.SetAccount(tk.Q, agent, "acct", "recorded"); err != nil {
			t.Fatal(err)
		}
		w.alive[agent] = true
		supervise(tk, agent)
		if stateOf(t, tk, agent) != states.Stalled {
			t.Fatal("no account could take the agent")
		}
	}
	room := ""
	tk.Login.Replacement = func(agent, exclude string) string {
		if exclude != "acct" {
			t.Fatalf("left the refused account in the pick: %q", exclude)
		}
		return room
	}
	supervise(tk, "a")
	if tk.recovered || stateOf(t, tk, "a") != states.Stalled {
		t.Fatal("retried without room")
	}
	room, w.performOK = "other", true
	w.running = "new session"
	supervise(tk, "a")
	if tk.recovered || w.did("handoff a") {
		t.Fatal("moved an agent that already changed accounts")
	}
	w.running = ""
	supervise(tk, "a")
	supervise(tk, "b")
	if !w.did("handoff a login other") || w.did("handoff b") {
		t.Fatal(w.calls)
	}
	tk.recovered = false
	supervise(tk, "b")
	if !w.did("handoff b login other") {
		t.Fatal(w.calls)
	}
}

func TestAFailedAccountHandoffDoesNotSpendThePassesRecovery(t *testing.T) {
	tk, w, _ := loginWorld(t, accountHeld, turnFailed)
	if err := db.SetAccount(tk.Q, "a", "acct", "recorded"); err != nil {
		t.Fatal(err)
	}
	w.alive["a"] = true
	supervise(tk, "a")
	tk.Login.Replacement = func(string, string) string { return "other" }
	w.performOK = false
	supervise(tk, "a")
	if !w.did("handoff a login other") || tk.recovered {
		t.Fatalf("recovered %t after a handoff that did not take: %v", tk.recovered, w.calls)
	}
}

func TestAccountRecoveryLeavesDeviceAndModelHoldsAlone(t *testing.T) {
	tk, _, _ := loginWorld(t, accountHeld, turnFailed)
	tk.Login.Replacement = func(string, string) string {
		t.Fatal("looked for a replacement for a different stop")
		return ""
	}
	for _, facts := range []map[string]string{{"login_node": "runner"}, {"cause": CreditsStall}} {
		if err := db.SetAccount(tk.Q, "a", "acct", "recorded"); err != nil {
			t.Fatal(err)
		}
		if err := statestest.Stalled(tk.Q, "a", "login", "held", facts); err != nil {
			t.Fatal(err)
		}
		supervise(tk, "a")
	}
}

// The daemon's own owed move whose start failed is picked again; a person's move stands.
func TestARefusedLoginWithAnOwedMoveReplacesOnlyTheDaemonsOwn(t *testing.T) {
	for asker, want := range map[string]string{"daemon": "other", "p1": "picked"} {
		tk, w, _ := loginWorld(t, accountHeld, turnFailed)
		if err := db.SetAccount(tk.Q, "a", "acct", "recorded"); err != nil {
			t.Fatal(err)
		}
		supervise(tk, "a")
		w.alive["a"] = false
		if err := sessiontest.Close(tk.Q, "a", "session"); err != nil {
			t.Fatal(err)
		}
		owed := sessionstate.End{Agent: "a", ID: "owed", Step: "starting", StepAt: 1, Why: "login", AskedBy: asker, Next: "fresh", NextAccount: "picked"}
		if _, _, err := sessionstate.AskEnd(tk.Q, owed, sessionstate.EndNow); err != nil {
			t.Fatal(err)
		}
		tk.Login.Replacement = func(string, string) string { return "other" }
		supervise(tk, "a")
		end, err := sessionstate.CurrentEnd(tk.Q, "a")
		if err != nil || end == nil || end.NextAccount != want {
			t.Fatalf("%s: %+v %v", asker, end, err)
		}
		if stalled := stateOf(t, tk, "a") == states.Stalled; stalled != (asker != "daemon") {
			t.Fatalf("%s: stalled %v", asker, stalled)
		}
	}
}

func TestARefusedWakeRetriesAfterASuccessOnAnEligibleAccount(t *testing.T) {
	tk, w := newWorld(t)
	w.alive["a"] = false
	setState(t, tk, "a", states.Idle, 0)
	if err := sessiontest.Close(tk.Q, "a", "session"); err != nil {
		t.Fatal(err)
	}
	fail := func() {
		t.Helper()
		if _, err := db.AddEvent(tk.Q, "a", "wake_failed"); err != nil {
			t.Fatal(err)
		}
		if err := statestest.Stalled(tk.Q, "a", "wake", "no start", nil); err != nil {
			t.Fatal(err)
		}
	}
	fail()
	denied := false
	tk.Login.NoRoomWake = func(string, int64) bool { return denied }
	tk.Login.Replacement = func(string, string) string { return "other" }
	supervise(tk, "a")
	if stateOf(t, tk, "a") != states.Stalled {
		t.Fatal("retried an unrelated wake failure")
	}
	denied = true
	if _, err := db.AddEventFor(tk.Q, "b", "wrong", "Stop"); err != nil {
		t.Fatal(err)
	}
	supervise(tk, "a")
	if stateOf(t, tk, "a") != states.Stalled {
		t.Fatal("a different account worked")
	}
	if _, err := db.AddEventFor(tk.Q, "b", "other", "Stop"); err != nil {
		t.Fatal(err)
	}
	supervise(tk, "a")
	if stateOf(t, tk, "a") != states.Queued {
		t.Fatal("the new account worked but the agent stayed stopped")
	}
	tk.recovered = false
	fail()
	supervise(tk, "a")
	if stateOf(t, tk, "a") != states.Stalled {
		t.Fatal("the same success caused a retry loop")
	}
}

func TestARefusedLoginWithNoSessionReturnsToTheStartPath(t *testing.T) {
	for _, closed := range []bool{true, false} {
		tk, w, _ := loginWorld(t, accountHeld, turnFailed)
		if err := db.SetAccount(tk.Q, "a", "acct", "recorded"); err != nil {
			t.Fatal(err)
		}
		supervise(tk, "a")
		w.alive["a"] = false
		if closed {
			if err := sessiontest.Close(tk.Q, "a", "session"); err != nil {
				t.Fatal(err)
			}
		}
		tk.Login.Replacement = func(string, string) string { return "other" }
		supervise(tk, "a")
		if stateOf(t, tk, "a") != states.Queued || w.did("handoff a") {
			t.Fatalf("closed %t: %v", closed, w.calls)
		}
		// A closed agent's wake resumes on its recorded (blocked) account unless the move to the room found is owed to it.
		owed, err := sessionstate.CurrentEnd(tk.Q, "a")
		if err != nil || (owed != nil) != closed || (closed && (owed.NextAccount != "other" || owed.Why != "login")) {
			t.Fatalf("closed %t: owed move %+v %v", closed, owed, err)
		}
	}
}
