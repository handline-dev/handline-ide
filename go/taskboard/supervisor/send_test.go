package supervisor

import (
	"testing"

	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestWallReasonCoversALimitAndAMovableParkOnly(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	if w := r.wallReason(r.DB, r.k(("bob")), nil); r.named(w) != "" {
		t.Fatal(w)
	}
	_ = sessiontest.Set(r.DB, r.k(("bob")), "PARKED", r.clock+100, "usage")
	_, _ = r.exec("INSERT INTO handoff(id, agent, trigger_kind, step, state, updated) VALUES('h', 'bob', 'usage', 'done', 'done', 5)")
	if w := r.wallReason(r.DB, r.k(("bob")), nil); r.named(w) != "bob is parked until its usage window rolls over" {
		t.Fatal(w)
	}
	_, _ = r.exec("UPDATE handoff SET trigger_kind = 'by hand'")
	if w := r.wallReason(r.DB, r.k(("bob")), nil); r.named(w) != "" {
		t.Fatalf("a hand park is not the wall: %q", w)
	}
	r.Waits = fakeWaits{limit: map[string]bool{r.k(("bob")): true}}
	if w := r.wallReason(r.DB, r.k(("bob")), nil); r.named(w) != "bob is at its usage limit" {
		t.Fatal(w)
	}
}

func TestSessionPresenceNeedsAWitnessAndWaitsAreBounded(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	if !r.sessionPresent(r.k("bob")) {
		t.Fatal("the table lists it")
	}
	r.Observer = fakeObserver{map[string]bool{}}
	r.Terminal = noSession{r.term}
	if r.sessionPresent(r.k("bob")) {
		t.Fatal("no witness, still present")
	}
	r.Observer = fakeObserver{map[string]bool{r.k(("bob")): true}}
	if r.WaitForSession(r.k("bob"), 1, "") != true {
		t.Fatal("not waited for")
	}
	if r.WaitForSession(r.k("alice"), 1, "") {
		t.Fatal("alice has no session")
	}
}
