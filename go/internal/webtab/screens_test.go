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
		"the app is gone":   func(_ *testing.T, _, w *peer, _ *Tabs, _ string) { w.cl.Close() },
		"the agent retires": func(_ *testing.T, _, _ *peer, tabs *Tabs, ann string) { tabs.Gone(ann) },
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

// The page of the web tab an agent drives is named in its view: a move or a new title tells it, a set that changes neither does not.
func TestAWebTabsPageMoveTellsItsAgentsView(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab}
	var mu sync.Mutex
	var told []string
	tabs.Hooks = Hooks{Changed: func(agent string) { mu.Lock(); told = append(told, agent); mu.Unlock() }}
	a, w := dialPeer(t, tabs, hubServer(d, hub, ann), "agent"), dialPeer(t, tabs, hubServer(d, hub, ""), "founder")
	set := func(n int, url, title string) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":%q,"title":%q,"endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`,
			url, title, 4100+n, token, n)))
	}
	result(t, w.call("webtab.serve", `"request_id":"s"`))
	set(1, "about:blank", "")
	got := make(chan map[string]any, 1)
	go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"u"`) }()
	w.notice("webtab_user")
	set(2, "about:blank", "")
	result(t, <-got)
	mu.Lock()
	told = nil
	mu.Unlock()
	set(3, "about:blank", "")
	set(4, "https://a.test/", "A")
	mu.Lock()
	if !slices.Equal(told, []string{ann}) {
		t.Errorf("told %v, want ann once: only the move tells", told)
	}
	mu.Unlock()
	if p, ok := tabs.Page(ann); !ok || p.URL != "https://a.test/" || p.Title != "A" || p.Bar != nil {
		t.Errorf("the page: %+v %v", p, ok)
	}
	if _, ok := tabs.Page("nobody"); ok {
		t.Error("an agent with no tab has no page")
	}

	bar := func(b Bar, rid string) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"https://a.test/","title":"A","endpoint":"http://127.0.0.1:4104/%s",`+
			`"can_back":%v,"can_forward":%v,"loading":%v,"request_id":%q`, token, b.CanBack, b.CanForward, b.Loading, rid)))
	}
	bar(Bar{CanBack: true, Loading: true}, "b1")
	bar(Bar{CanBack: true, Loading: true}, "b2")
	mu.Lock()
	if !slices.Equal(told, []string{ann, ann}) {
		t.Errorf("told %v, want once more: the bar changed once", told)
	}
	mu.Unlock()
	if p, _ := tabs.Page(ann); p.Bar == nil || *p.Bar != (Bar{CanBack: true, Loading: true}) {
		t.Errorf("the bar: %+v", p.Bar)
	}
	nav := func(how, url string) error { return tabs.Input(ann, screenpipe.Input{Kind: "nav", Go: how, URL: url}) }
	if nav("forward", "") == nil || nav("open", "file:///etc/hosts") == nil {
		t.Error("a move the tab cannot make was taken")
	}
	for _, m := range [][2]string{{"back", ""}, {"reload", ""}, {"stop", ""}, {"open", "https://b.test/"}} {
		if err := nav(m[0], m[1]); err != nil {
			t.Errorf("%s: %v", m[0], err)
		}
		if ev, _ := w.notice("webtab_input")["event"].(map[string]any); ev["kind"] != "nav" || ev["go"] != m[0] || ev["url"] != m[1] {
			t.Errorf("the app got %v for %s", ev, m[0])
		}
	}
	bar(Bar{CanForward: true}, "b3")
	if nav("back", "") == nil || nav("forward", "") != nil {
		t.Error("back with nothing there was taken, or forward with a page there refused")
	}
}
