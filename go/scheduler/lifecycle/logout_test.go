package lifecycle

import (
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

func TestALogoutEndsASessionNoCloseWouldAndStartsNothing(t *testing.T) {
	m, _, tm := newManager(t)
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	run := sessionUp(m, tm)
	run.status = "busy"
	tm.busy, tm.bgWork, tm.dialog = true, "2 background tasks", &term.Blocker{}
	check(sessiontest.Set(m.Q, "a", states.Handoff, 0, ""))
	check(sessiontest.Handoff(m.Q, "h1", "a", "sess-1", "context", m.now()+600))
	ok, said, err := m.EndForLogout("a")
	if err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	row, _ := db.GetAgentState(m.Q, "a")
	if !row.Closed() || row.State != states.Idle || !tm.closedPane {
		t.Fatalf("%+v", row)
	}
	if h, err := sessionstate.CurrentEnd(m.Q, "a"); err != nil || h != nil {
		t.Fatalf("handoff left in flight: %+v %v", h, err)
	}
	if sp := m.Spawn.(*fakeSpawn); len(sp.startedIn) != 0 || len(tm.relaunched) != 0 {
		t.Fatalf("started %v, typed %v", sp.startedIn, tm.relaunched)
	}
}

// A closed agent's move has no session to end: the logout records no close and the move stays owed.
func TestALogoutKeepsTheMoveOwedToAClosedAgent(t *testing.T) {
	m, _, _ := newManager(t)
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	owed := sessionstate.End{Agent: "a", ID: "owed", Step: "starting", StepAt: m.now(), Why: "forced", AskedBy: "p1", Next: "fresh", NextAccount: "beta"}
	_, _, err := sessionstate.AskEnd(m.Q, owed, sessionstate.EndNow)
	check(err)
	if ok, said, err := m.EndForLogout("a"); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	if end, err := sessionstate.CurrentEnd(m.Q, "a"); err != nil || end == nil || end.Why != "forced" || end.NextAccount != "beta" {
		t.Fatalf("%+v %v", end, err)
	}
}

// A start under way has its terminal on record while the closed mark of the last session still stands.
func TestALogoutClosesTheTerminalOfASessionStillStarting(t *testing.T) {
	m, _, tm := newManager(t)
	check(sessiontest.Close(m.Q, "a", "sess-1"))
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	if ok, said, err := m.EndForLogout("a"); err != nil || !ok || !tm.closedPane {
		t.Fatalf("%v %q %v, closed %v", ok, said, err, tm.closedPane)
	}
}

func TestALogoutHoldWaitsForALaunchUnderWay(t *testing.T) {
	t.Parallel()
	l := &Launcher{}
	l.logouts.starting.RLock()
	held := make(chan struct{})
	go func() {
		defer close(held)
		l.HoldLogout("", "main")
	}()
	select {
	case <-held:
		t.Fatal("held with a launch under way")
	case <-time.After(50 * time.Millisecond):
	}
	l.logouts.starting.RUnlock()
	<-held
}

func TestAHeldLogoutKeepsStartsOffThatAccountOnThatMachineOnly(t *testing.T) {
	t.Parallel()
	l := &Launcher{Ports: LaunchPorts{Accounts: fakeAccounts{true}}}
	release := l.HoldLogout("", "main")
	if l.loggedInOn(machine{}, "main") || !l.loggedInOn(machine{}, "other") {
		t.Fatal("the hold is not on main alone")
	}
	if !l.loggedInOn(machine{node: "n1", dirs: map[string]string{"main": "d"}}, "main") {
		t.Fatal("the hold reached another machine")
	}
	release()
	release()
	if !l.loggedInOn(machine{}, "main") {
		t.Fatal("still held")
	}
}
