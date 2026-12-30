package loadgate

import (
	"testing"
	"time"

	"github.com/handline/handline/go/kit/hold"
)

// A force start lets one agent past its machine's CPU limit for a while; it never passes the pause or a machine that cannot run it.
func TestAPassLetsOneAgentPastACPULimitOnlyForAWhile(t *testing.T) {
	now := time.Unix(1000, 0)
	busy := hold.List{{Kind: hold.CPULimit, Name: "Mac mini", Cause: "it is at its CPU limit"}}
	held := busy
	g := &Gate{Now: func() time.Time { return now }, Reasons: func(string) hold.List { return held }}
	if len(g.Held("amy")) != 1 {
		t.Fatal("at the limit and not held")
	}
	g.Pass("amy")
	if len(g.Held("amy")) != 0 || len(g.Held("bob")) != 1 {
		t.Fatal("the pass is amy's alone")
	}
	for _, other := range []hold.List{{{Kind: hold.Paused}}, {{Kind: hold.DeviceOffline, Name: "Mac mini", Cause: "it is offline"}}, {busy[0], {Kind: hold.Paused}}} {
		held = other
		if len(g.Held("amy")) == 0 {
			t.Fatalf("a pass went past %q", other.Text())
		}
	}
	held = busy
	now = now.Add(PassFor)
	if len(g.Held("amy")) == 0 {
		t.Fatal("the pass outlived PassFor")
	}
	g.Pass("amy")
	g.Unpass("amy")
	if len(g.Held("amy")) == 0 {
		t.Fatal("a pass taken back still passes")
	}
}

func TestANilGateHoldsNothing(t *testing.T) {
	var g *Gate
	if len(g.Held("amy")) != 0 || g.Passed("amy") {
		t.Fatal("a nil gate held")
	}
	g.Unpass("amy")
	if len((&Gate{}).Held("amy")) != 0 {
		t.Fatal("a gate with nothing to ask held")
	}
}
