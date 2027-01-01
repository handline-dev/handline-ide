package lifecycle

import (
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states/statestest"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/scheduler/session"
)

// What a wake that started nothing had: no handoff record it took, and no session of another's running.
const (
	tookNoRecord = false
	notForeign   = false
)

// A handoff that keeps timing out with its session up and no turn between stalls at the threshold: the session the sweep sees running
// and the retry the tick wakes it for end nothing.
func TestAHandoffFailingWithItsSessionUpStallsAtThree(t *testing.T) {
	alive := map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(7)}}
	r, _ := newRec(t, alive)
	ok(t, sessionstate.Terminal(r.Q, "a", "t1", "/wt"))
	for i := 1; i <= verdict.MaxTries; i++ {
		if _, err := r.Q.Exec("INSERT INTO handoff(id, agent, trigger_kind, step, deadline, state, updated) VALUES(?,'a','context','requested',4000,'in_flight',1)", i); err != nil {
			t.Fatal(err)
		}
		if _, err := r.ExpireHandoffs(); err != nil {
			t.Fatal(err)
		}
		if i < verdict.MaxTries {
			ok(t, sessiontest.Set(r.Q, "a", states.Idle, 0, "")) // the retry is due
			var acts []string
			if err := r.Sweep(&acts); err != nil {
				t.Fatal(err)
			}
		}
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Stalled || row.StopTries != verdict.MaxTries {
		t.Fatalf("%+v", row)
	}
}

// A launch that always fails after the move's handoff record was taken whole stalls at the threshold: the record is the daemon's own step.
func TestALaunchThatAlwaysFailsAfterAGoodRecordStallsAtThree(t *testing.T) {
	m, _, _ := newManager(t)
	ok(t, sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	for range verdict.MaxTries {
		ok(t, sessiontest.Close(m.Q, "a", "sess-1"))
		if _, moved := m.moveElsewhere("a", "sess-1", "beta", "a wall"); !moved {
			t.Fatal("the record was not taken")
		}
		m.wakeFailed("a", "sess-1", "no session came up", tookNoRecord, notForeign)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row.State != states.Stalled || row.StopKind.String != string(verdict.StuckWake) {
		t.Fatalf("%+v", row)
	}
}

// A good wake between failed ones does not end the streak: the next failure that reaches the threshold stalls.
func TestAGoodWakeBetweenFailedOnesStillStallsAtThree(t *testing.T) {
	m, d, tm := newManager(t)
	d.waitingMsg = "Here is your request."
	d.tookPrompt = true
	ok(t, sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	m.wakeFailed("a", "", "no session came up", tookNoRecord, notForeign)
	m.wakeFailed("a", "", "no session came up", tookNoRecord, notForeign)
	tm.launchOK = true
	ok(t, sessiontest.Close(m.Q, "a", "sess-1"))
	if ok, said, err := m.WakeAgent("a", WakeOpts{Force: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	m.wakeFailed("a", "", "no session came up", tookNoRecord, notForeign)
	if row, _ := db.GetAgentState(m.Q, "a"); row.State != states.Stalled || row.StopTries != verdict.MaxTries {
		t.Fatalf("%+v", row)
	}
}

// A handoff that times out for an agent stalled already leaves the stall as it is.
func TestAHandoffTimingOutLeavesAStallAlreadyRaised(t *testing.T) {
	r, _ := newRec(t, nil)
	ok(t, statestest.Stalled(r.Q, "a", string(verdict.StuckTrust), TrustStall, nil))
	if _, err := r.Q.Exec("INSERT INTO handoff(id, agent, trigger_kind, step, deadline, state, updated) VALUES('h','a','x','requested',4000,'in_flight',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ExpireHandoffs(); err != nil {
		t.Fatal(err)
	}
	if row, _ := db.GetAgentState(r.Q, "a"); row.State != states.Stalled || row.StopKind.String != string(verdict.StuckTrust) {
		t.Fatalf("%+v", row)
	}
}

// A wake refused for want of an account is a wait on an account, which counts no failed wake and stalls nothing: the next tick reads the
// accounts again. A failure with no refusal is still a wake stop.
func TestAWakeRefusedForWantOfAnAccountWaitsAndStallsNothing(t *testing.T) {
	m, _, _ := newManager(t)
	ok(t, sessiontest.Close(m.Q, "a", "sess-1"))
	if _, err := db.AddEvent(m.Q, "a", LaunchRefusedKind, db.KV{K: "why", V: "no account can take one more agent"}, db.KV{K: "no_account", V: true}); err != nil {
		t.Fatal(err)
	}
	why := m.waitIfHeld("a", "no account can take one more agent")
	if !hold.Waiting(why) || !strings.Contains(why, "no account can take it now") {
		t.Fatalf("not a wait: %q", why)
	}
	if row, _ := db.GetAgentState(m.Q, "a"); row != nil && (row.State == states.Stalled || row.StopTries != 0) {
		t.Fatalf("a wait on an account stalled the agent: %+v", row)
	}
	m2, _, _ := newManager(t)
	m2.wakeFailed("b", "", "no session came up", tookNoRecord, notForeign)
	if row, _ := db.GetAgentState(m2.Q, "b"); row.StopKind.String != string(verdict.StuckWake) {
		t.Fatalf("a failure with no refusal is still a wake stop: %+v", row)
	}
}
