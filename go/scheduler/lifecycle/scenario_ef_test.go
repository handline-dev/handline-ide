package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

// A person's move and the place it lands on the real Launcher and usage adapter (placeRig), the clock moved by hand.

// F5: a restart rebuilds the counts from what the store holds: a new adapter over the same store counts the same, a reservation held
// before the restart still holds, and an agent both running and held is one.
func TestF5ARestartRebuildsTheCountsFromTheStore(t *testing.T) {
	r := newPlaceRig(t, "alpha", "beta")
	r.l.place(machine{}, "x", false, "")
	r.l.place(machine{}, "y", false, "")
	_ = sessiontest.Set(r.q, "y", states.Running, 0, "") // y's session reported; its hold is still there
	db.SetAccount(r.q, "y", "beta", "")
	before := map[string]int{"alpha": activeOn(t, r.u, r.q, "alpha", ""), "beta": activeOn(t, r.u, r.q, "beta", "")}
	fresh := &UsageAdapter{Env: r.u.Env, Q: r.q}
	for a, n := range before {
		if got := activeOn(t, fresh, r.q, a, ""); got != n || n != 2 {
			t.Fatalf("%s: %d before the restart, %d after, want 2 each", a, n, got)
		}
	}
}

// F7: an account that logs out while agents run on it: they are not ended, its count still shows them, and new starts go elsewhere.
func TestF7ALoggedOutAccountKeepsItsAgentsAndTakesNoStarts(t *testing.T) {
	r := newPlaceRig(t, "alpha", "beta")
	r.l.Ports.Accounts = loggedOut{"alpha": true}
	if acct, _ := r.l.place(machine{}, "x", false, ""); acct != "beta" {
		t.Fatalf("a start went to %q", acct)
	}
	if row, _ := db.GetAgentState(r.q, "run-alpha"); row.State != states.Running {
		t.Fatalf("the running agent was touched: %+v", row)
	}
	if n := activeOn(t, r.u, r.q, "alpha", ""); n != 1 {
		t.Fatalf("alpha's count: %d", n)
	}
}

// loggedOut is the accounts port with these accounts logged out.
type loggedOut map[string]bool

func (l loggedOut) MayStart(acct string) bool { return !l[acct] }
func (loggedOut) LoginCommand(acct string) (string, error) {
	return fakeAccounts{}.LoginCommand(acct)
}
func (loggedOut) EnvFrom(env map[string]string, acct, agent string) map[string]string {
	return fakeAccounts{}.EnvFrom(env, acct, agent)
}

// F6: a daemon restarted mid-handoff finishes it from the step it reached: the record is taken, nothing is started, and the agent stays
// on the one account it was on until its wake.
func TestF6ARestartMidHandoffEndsOnOneAccountWithItsRecord(t *testing.T) {
	g := newTermMoveRig(t)
	db.SetAccount(g.m.Q, "a", "acct", "")
	if err := sessiontest.Handoff(g.m.Q, "h1", "a", "s", "usage", 0); err != nil {
		t.Fatal(err)
	}
	h, _ := sessionstate.CurrentEnd(g.m.Q, "a")
	g.v = newMoveRigOn(g.m, g.l).v // the restarted daemon's mover
	if err := g.v.ResumeHandoff(*h); err != nil {
		t.Fatal(err)
	}
	row := g.row(t)
	if row.Account.String != "acct" || row.State != states.Parked || len(g.sp.startedIn) != 0 {
		t.Fatalf("%+v started %v", row, g.sp.startedIn)
	}
	if left, _ := sessionstate.CurrentEnd(g.m.Q, "a"); left != nil {
		t.Fatalf("still in flight: %+v", left)
	}
	var step, state string
	if err := g.m.Q.QueryRow("SELECT step, state FROM handoff WHERE id = 'h1'").Scan(&step, &state); err != nil || step != "released" || state != "done" {
		t.Fatalf("the record step did not run to its end: %s %s %v", step, state, err)
	}
}
