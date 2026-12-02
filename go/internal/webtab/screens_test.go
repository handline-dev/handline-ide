package webtab

import (
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
)

// An agent's browser is in its screens while it drives a web tab, and leaves them the moment it lets go of the tab by any road, unless
// its own browser runs: then it stays, without the tab.
func TestABrowserLeavesTheScreensWithItsWebTab(t *testing.T) {
	roads := map[string]func(t *testing.T, a, w *peer, tabs *Tabs, ann string){
		"the agent lets go": func(t *testing.T, a, _ *peer, _ *Tabs, _ string) {
			result(t, a.call("webtab.release", `"request_id":"r"`))
		},
		"the app drops it": func(t *testing.T, _, w *peer, _ *Tabs, _ string) {
			result(t, w.call("webtab.drop", `"tab":"t1","request_id":"d"`))
		},
		"the app is gone":  func(_ *testing.T, _, w *peer, _ *Tabs, _ string) { w.cl.Close() },
		"the session ends": func(_ *testing.T, _, _ *peer, tabs *Tabs, ann string) { tabs.Release(ann) },
	}
	for name, road := range roads {
		for _, ownRuns := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, own browser running %v", name, ownRuns), func(t *testing.T) {
				home := t.TempDir()
				d := teamtest.Seed(t, home, "gp", "gp/ann")
				ann := teamtest.Key(t, home, "gp/ann")
				tabs := New()
				hub := &screenpipe.Hub{Open: func(string, string) (screenpipe.Source, error) { return nil, screenpipe.ErrNotOpen },
					WebTab: tabs.Tab}
				var mu sync.Mutex
				var told []string
				tabs.Hooks = Hooks{Hold: hub.HoldTab, Held: hub.HeldTab, Unhold: func(agent string) { _ = hub.GiveBackTab(agent, nil) },
					Changed: func(agent string) { mu.Lock(); told = append(told, agent); mu.Unlock() }}
				a, w := dialPeer(t, tabs, hubServer(d, hub, ann), "agent"), dialPeer(t, tabs, hubServer(d, hub, ""), "founder")
				set := func(n int) {
					result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`, 4100+n, token, n)))
				}
				read := func() { result(t, a.call("screen.act", `"source":"browser","kind":"read"`)) }
				if ownRuns {
					read()
				}
				result(t, w.call("webtab.serve", `"request_id":"s"`))
				set(1)
				got := make(chan map[string]any, 1)
				go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"u"`) }()
				w.notice("webtab_user")
				set(2)
				result(t, <-got)
				read()
				if s := hub.Sources(ann); len(s) != 1 || s[0].(map[string]any)["web_tab"] != "t1" {
					t.Fatalf("driving the tab: %v", s)
				}
				mu.Lock()
				told = nil
				mu.Unlock()

				road(t, a, w, tabs, ann)
				want := 0
				if ownRuns {
					want = 1
				}
				deadline := time.Now().Add(5 * time.Second)
				for {
					s := hub.Sources(ann)
					mu.Lock()
					seen := slices.Contains(told, ann)
					mu.Unlock()
					if len(s) == want && seen && (want == 0 || s[0].(map[string]any)["web_tab"] == nil) {
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("after the tab was let go of: screens %v, view told %v", s, seen)
					}
					time.Sleep(10 * time.Millisecond)
				}
			})
		}
	}
}

// A tab list opens no page: an agent with neither its own browser nor a web tab has no screen after it.
func TestATabListOpensNoScreen(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab}
	a := dialPeer(t, tabs, hubServer(d, hub, ann), "agent")
	result(t, a.call("screen.act", `"source":"browser","kind":"tab"`))
	if got := hub.Sources(ann); len(got) != 0 {
		t.Fatalf("screens after a tab list: %v", got)
	}
}
