package lifecycle

import (
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

// diesOnce is a delivery whose first launch takes the prompt and brings no session.
type diesOnce struct {
	*fakeDelivery
	calls int
}

func (d *diesOnce) WaitForSession(agent string, seconds int, prompt string) bool {
	if d.calls++; d.calls == 1 {
		_ = os.Remove(prompt)
		return false
	}
	return d.fakeDelivery.WaitForSession(agent, seconds, prompt)
}

func TestAResumeThatTakesThePromptAndDiesStartsFresh(t *testing.T) {
	m, d, tm := newManager(t)
	m.Delivery = &diesOnce{fakeDelivery: d}
	d.waitingMsg, d.tookPrompt, tm.launchOK = "work", true, true
	_ = sessionstate.Terminal(m.Q, "a", "t1", "/wt")
	sessiontest.Close(m.Q, "a", "sess-1")
	if _, err := db.AddEvent(m.Q, "a", "Stop"); err != nil {
		t.Fatal(err)
	}
	ok, said, err := m.WakeAgent("a", WakeOpts{Force: true})
	if err != nil || !ok || len(tm.relaunched) != 2 || strings.Contains(tm.relaunched[1], "--resume") {
		t.Fatalf("%v %q %v %q", ok, said, err, tm.relaunched)
	}
}

// With no terminal there is no start to wait for, whatever the end was prepared for.
func TestAStopOfAStartThatOpenedNothingIsSettled(t *testing.T) {
	m, _, _ := newManager(t)
	_ = sessionstate.Terminal(m.Q, "a", "", "/wt")
	sessiontest.Close(m.Q, "a", "")
	end := sessionstate.End{Agent: "a", ID: "stop", Step: "starting", StepAt: 1, Why: "stop", AskedBy: "p1", Next: "nothing", LaunchRev: 1}
	if inserted, err := sessionstate.InsertEnd(m.Q, end); err != nil || !inserted {
		t.Fatalf("%v %v", inserted, err)
	}
	current, err := sessionstate.CurrentEnd(m.Q, "a")
	if err != nil {
		t.Fatal(err)
	}
	said := m.stopStartingEnd("a", *current)
	if left, err := sessionstate.CurrentEnd(m.Q, "a"); err != nil || left != nil {
		t.Fatalf("%q left %+v %v", said, left, err)
	}
}

// A person's Stop of a start that cannot be read yet is kept, to be carried out when it can.
func TestAStopIsKeptWhileAWakeIsUnsettled(t *testing.T) {
	m, _, tm := newManager(t)
	sessionUp(m, tm)
	_ = sessionstate.Terminal(m.Q, "a2", "", "/wt")
	sessiontest.Close(m.Q, "a2", "")
	launch, _, err := m.beginWakeLaunch("a2", nil, nil, nil)
	if err != nil || launch == nil {
		t.Fatalf("%+v %v", launch, err)
	}
	if _, err := db.AddEvent(m.Q, "a2", db.SessionPreparedKind, db.KV{K: "wake", V: launch.ID}, db.KV{K: "launch", V: "old"}); err != nil {
		t.Fatal(err)
	}
	ok, said, _, err := m.CloseAgentCause("a2", SessionStatus{}, CloseOpts{Person: true, By: "p1"})
	end, endErr := sessionstate.CurrentEnd(m.Q, "a2")
	if err != nil || !ok || endErr != nil || end == nil || end.Why != "stop" || end.Next != "nothing" {
		t.Fatalf("%v %q %v, end %+v %v", ok, said, err, end, endErr)
	}
}
