package webtab

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
)

// The end of a tab's hold runs after the tabs' lock is let go of: run late, it leaves the hold a person has meanwhile made of the tab
// the agent was given in its place, whether or not they held the old one too.
func TestALateEndOfALeftTabsHoldLeavesTheNextOnes(t *testing.T) {
	for name, heldBefore := range map[string]bool{"the old tab was free": false, "the same person held the old tab": true} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			d := teamtest.Seed(t, home, "gp", "gp/ann")
			ann := teamtest.Key(t, home, "gp/ann")
			tabs := New()
			hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
			var first atomic.Bool
			reached, open := make(chan struct{}), make(chan struct{})
			tabs.Hooks = Hooks{Hold: hub.HoldTab, Held: hub.HeldTab, Unhold: func(agent string) {
				if first.CompareAndSwap(false, true) {
					close(reached)
					<-open
				}
				hub.GiveBackLeftTab(agent)
			}}
			dial := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ""), "founder") }
			serving, person := dial(), dial()
			result(t, serving.call("webtab.serve", `"request_id":"s"`))
			for n, tab := range []string{"t1", "t2"} {
				result(t, serving.call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`,
					tab, 4101+n, token, n)))
			}
			give := func(tab string) {
				if _, _, err := tabs.assign(tab, ann, unlessUsed); err != nil {
					t.Fatal(err)
				}
			}
			give("t1")
			if heldBefore {
				result(t, person.call("webtab.held", `"tab":"t1","request_id":"h1"`))
				if hub.HeldTab(ann) == "" {
					t.Fatal("the old tab was not held")
				}
			}
			dropped := make(chan map[string]any, 1)
			go func() { dropped <- serving.call("webtab.drop", `"tab":"t1","request_id":"d"`) }()
			select {
			case <-reached:
			case <-time.After(5 * time.Second):
				t.Fatal("the drop ended no hold")
			}
			give("t2")
			result(t, person.call("webtab.held", `"tab":"t2","request_id":"h2"`))
			close(open)
			result(t, <-dropped)
			if hub.HeldTab(ann) == "" {
				t.Fatal("the old tab's late end gave back the hold of the new one")
			}
			result(t, person.call("webtab.drop", `"tab":"t2","request_id":"d2"`))
			if who := hub.HeldTab(ann); who != "" {
				t.Fatalf("%q still holds a tab that is gone", who)
			}
		})
	}
}

// A person's pause that reaches the hub after the agent was given another tab holds nothing.
func TestAPauseOfALeftTabHoldsNothing(t *testing.T) {
	use := uint64(2)
	hub := &screenpipe.Hub{TabUse: func(string) uint64 { return use }}
	hub.HoldTab("ann", "Sam", 1)
	if who := hub.HeldTab("ann"); who != "" {
		t.Fatalf("held by %q", who)
	}
}
