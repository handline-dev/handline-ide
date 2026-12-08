package loadgate

import (
	"testing"
	"time"
)

// A force start lets one agent past its machine's CPU limit for a while; it never passes the pause or a machine that cannot run it.
func TestAPassLetsOneAgentPastACPULimitOnlyForAWhile(t *testing.T) {
	now := time.Unix(1000, 0)
	held := Busy("Mac mini is at its CPU limit")
	g := &Gate{Now: func() time.Time { return now }, Paused: func(string) string { return held }}
	if g.Held("amy") != held {
		t.Fatal("at the limit and not held")
	}
	g.Pass("amy")
	if g.Held("amy") != "" || g.Held("bob") != held {
		t.Fatal("the pass is amy's alone")
	}
	for _, other := range []string{"Waiting: new work is paused.", "Waiting: Mac mini is set to Off. It starts when its machine can take it."} {
		held = other
		if g.Held("amy") != other {
			t.Fatalf("a pass went past %q", other)
		}
	}
	held = Busy("Mac mini is at its CPU limit")
	now = now.Add(PassFor)
	if g.Held("amy") == "" {
		t.Fatal("the pass outlived PassFor")
	}
	g.Pass("amy")
	g.Unpass("amy")
	if g.Held("amy") == "" {
		t.Fatal("a pass taken back still passes")
	}
}

func TestANilGateHoldsNothing(t *testing.T) {
	var g *Gate
	if g.Held("amy") != "" || g.Passed("amy") {
		t.Fatal("a nil gate held")
	}
	g.Unpass("amy")
	if (&Gate{}).Held("amy") != "" {
		t.Fatal("a gate with nothing to ask held")
	}
}

func TestABusyReasonIsAHoldWithItsMachineAsTheCause(t *testing.T) {
	why := Busy("Mac mini is at its CPU limit.")
	if why != "Waiting: Mac mini is at its CPU limit. It starts by itself when it calms down." || !IsHeld(why) || !IsBusy(why) {
		t.Fatalf("%q", why)
	}
	if Cause(why) != "Mac mini is at its CPU limit" {
		t.Fatalf("cause %q", Cause(why))
	}
	if IsBusy("Waiting: Mac mini is set to Off. It starts when its machine can take it.") || IsBusy("busy. It starts by itself when it calms down.") {
		t.Fatal("another reason read as busy")
	}
}
