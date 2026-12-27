package pause

import (
	"testing"
	"time"

	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

func TestAPauseHoldsUntilItsUntilAndASecondKeepsItsSince(t *testing.T) {
	q := storetest.Open(t)
	at := time.Unix(1000, 0)
	if p, err := Get(q, at); err != nil || p != nil || !Held(q, at).None() {
		t.Fatalf("off by default: %v %v", p, err)
	}
	if _, err := Set(q, at, 2000); err != nil {
		t.Fatal(err)
	}
	if why := Held(q, at.Add(time.Second)); !why.IsPause() {
		t.Fatalf("not held: %q", why.Text())
	}
	s, err := Set(q, at.Add(500*time.Second), 0)
	if err != nil || s != (State{Since: 1000}) {
		t.Fatalf("a pause while paused: %+v %v", s, err)
	}
	if p, _ := Get(q, time.Unix(5000, 0)); p == nil {
		t.Fatal("a pause with no until ended by itself")
	}
	Set(q, time.Unix(5000, 0), 6000)
	if p, _ := Get(q, time.Unix(5999, 0)); p == nil {
		t.Fatal("ended before its until")
	}
	if p, _ := Get(q, time.Unix(6000, 0)); p != nil {
		t.Fatalf("held at its until: %+v", p)
	}
	if s, _ := Set(q, time.Unix(7000, 0), 0); s.Since != 7000 {
		t.Fatalf("a pause after one that ended took its since: %+v", s)
	}
	if err := Clear(q); err != nil {
		t.Fatal(err)
	}
	if p, _ := Get(q, time.Unix(7000, 0)); p != nil {
		t.Fatal("still paused after Clear")
	}
}

func TestTheReasonIsAHoldAndSaysUntilWhen(t *testing.T) {
	open, timed := Reason(State{Since: 1}), Reason(State{Since: 1, Until: 1000})
	for _, why := range []hold.Reason{open, timed} {
		if !why.IsPause() || why.HoldsAll() {
			t.Fatalf("%q", why.Text())
		}
	}
	if open.Text() == timed.Text() {
		t.Fatal("the until is not said")
	}
}

// Starts are held everywhere by the hold first, then by every machine being Off; a board with no machine yet holds nothing. Only the
// no-machine reasons hold a person's message too.
func TestStartsAreHeldByTheHoldAndByEveryMachineOff(t *testing.T) {
	q := storetest.Open(t)
	at := time.Unix(1000, 0)
	if why := StartsHeld(q, at); len(why) != 0 {
		t.Fatalf("no machine yet: %q", why.Text())
	}
	if _, err := q.Exec("INSERT INTO nodes(id, joined_at, working) VALUES('m0', 1, 0), ('r1', 2, 1)"); err != nil {
		t.Fatal(err)
	}
	if why := StartsHeld(q, at); len(why) != 0 {
		t.Fatalf("one machine On: %q", why.Text())
	}
	storetest.Exec(t, q, "UPDATE nodes SET working = 0")
	if why := StartsHeld(q, at); why.First().Kind != hold.NoDeviceOn || !why.HoldsAll() {
		t.Fatalf("every machine Off: %q", why.Text())
	}
	storetest.Exec(t, q, "UPDATE nodes SET working = 1 WHERE id = 'r1'")
	if why := StartsHeld(q, at); len(why) != 0 {
		t.Fatalf("a machine switched On lets work go at once: %q", why.Text())
	}
	storetest.Exec(t, q, "UPDATE nodes SET working = 0")
	if _, err := Set(q, at, 0); err != nil {
		t.Fatal(err)
	}
	why := StartsHeld(q, at)
	if why.First().Kind != hold.Paused || !why.Has(hold.NoDeviceOn) || !why.HoldsAll() {
		t.Fatalf("the hold and every machine Off both hold, the hold first: %+v", why)
	}
	if err := Clear(q); err != nil {
		t.Fatal(err)
	}
	if why := StartsHeld(q, at); why.First().Kind != hold.NoDeviceOn {
		t.Fatalf("a resume leaves the machines' reason: %+v", why)
	}
}
