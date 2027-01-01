package webtab

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/protocol/rpc"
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
					WebTab: tabs.Tab, TabUse: tabs.TabUse}
				var mu sync.Mutex
				var told []string
				var gone []string
				var order []string
				tabs.Hooks = Hooks{Hold: hub.HoldTab, Held: hub.HeldTab, Unhold: func(agent string) {
					mu.Lock()
					order = append(order, "unhold")
					mu.Unlock()
					hub.GiveBackLeftTab(agent)
				},
					Changed: func(agent string) { mu.Lock(); told = append(told, agent); mu.Unlock() },
					Gone: func(agent string) {
						mu.Lock()
						gone = append(gone, agent)
						order = append(order, "gone")
						mu.Unlock()
						hub.TabGone(agent)
					}}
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
				needsGone := name == "the app drops it" || name == "the app is gone"
				var waiting chan map[string]any
				if needsGone {
					waiting = make(chan map[string]any, 1)
					go func() { waiting <- a.call("screen.need", `"source":"browser","for":"sign in"`) }()
					deadline := time.Now().Add(5 * time.Second)
					for hub.Sources(ann)[0].(map[string]any)["needs"] != "login" {
						if time.Now().After(deadline) {
							t.Fatal("the login wait did not begin")
						}
						time.Sleep(10 * time.Millisecond)
					}
					hub.HoldTab(ann, "the person", tabs.TabUse(ann))
				}
				mu.Lock()
				told = nil
				order = nil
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
					goneSeen := slices.Contains(gone, ann)
					mu.Unlock()
					if len(s) == want && seen && (!needsGone || goneSeen) && (want == 0 || s[0].(map[string]any)["web_tab"] == nil) {
						mu.Lock()
						if needsGone && !slices.Equal(order, []string{"gone", "unhold"}) {
							t.Errorf("tab loss callbacks: %v", order)
						}
						mu.Unlock()
						break
					}
					if time.Now().After(deadline) {
						t.Fatalf("after the tab was let go of: screens %v, view told %v", s, seen)
					}
					time.Sleep(10 * time.Millisecond)
				}
				if needsGone {
					if got := <-waiting; !strings.Contains(errText(got), "was closed") {
						t.Fatalf("held login after tab loss: %v", got)
					}
				}
			})
		}
	}
}

func TestAnAwayTabsGraceEndingTellsTheAgentItIsGone(t *testing.T) {
	tabs := New()
	tabs.tabs["tab"] = Tab{ID: "tab", away: true}
	tabs.users["tab"] = "agent"
	var gone string
	tabs.Hooks.Gone = func(agent string) { gone = agent }
	tabs.goneAway(nil)
	if gone != "agent" {
		t.Fatalf("tab gone told %q", gone)
	}
}

// The news that a tab went away is told off the tabs' lock. A login the agent waits for on the tab it has by then stays, and the one it
// waited for on the tab that went is over.
func TestALateTabLossEndsOnlyItsOwnLoginWait(t *testing.T) {
	for name, oldWaits := range map[string]bool{"a wait on the old tab": true, "no wait on the old tab": false} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			d := teamtest.Seed(t, home, "gp", "gp/ann")
			ann := teamtest.Key(t, home, "gp/ann")
			tabs := New()
			hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
			held, release, told := make(chan struct{}), make(chan struct{}), make(chan struct{})
			var later atomic.Bool // the old tab's news alone is held back
			tabs.Hooks = Hooks{Gone: func(agent string) {
				if later.Swap(true) {
					hub.TabGone(agent)
					return
				}
				close(held)
				<-release
				hub.TabGone(agent)
				close(told)
			}}
			server := func(agent string) *rpc.Server { return hubServer(d, hub, agent) }
			waiter := func() *peer { return dialPeer(t, tabs, server(ann), "agent") }
			a, first, next := waiter(), dialPeer(t, tabs, server(""), "founder"), dialPeer(t, tabs, server(""), "founder")
			use := func(app *peer, id string) {
				t.Helper()
				useTab(t, a, app, id, id)
			}
			need := func(p *peer, what string) chan map[string]any {
				t.Helper()
				return needLogin(t, hub, ann, p, what)
			}
			answered := func(got chan map[string]any, what string) {
				t.Helper()
				select {
				case r := <-got:
					if !strings.Contains(errText(r), "was closed") {
						t.Fatalf("%s: %v", what, r)
					}
				case <-time.After(5 * time.Second):
					t.Fatalf("%s: still waiting", what)
				}
			}
			use(first, "t1")
			var old chan map[string]any
			if oldWaits {
				old = need(waiter(), "old")
			}
			dropped := make(chan map[string]any, 1)
			go func() { dropped <- first.call("webtab.drop", `"tab":"t1","request_id":"drop"`) }()
			<-held
			use(next, "t2")
			replacement := need(waiter(), "new")
			if oldWaits {
				answered(old, "the old tab's wait")
			}
			close(release)
			<-told
			result(t, <-dropped)
			if rows := hub.Sources(ann); len(rows) != 1 || rows[0].(map[string]any)["needs"] != "login" {
				t.Fatalf("the new tab's wait after the old tab's news: %v", rows)
			}
			select {
			case got := <-replacement:
				t.Fatalf("the new tab's wait was answered: %v", got)
			default:
			}
			result(t, next.call("webtab.drop", `"tab":"t2","request_id":"drop2"`))
			answered(replacement, "the new tab's wait as its own tab goes")
		})
	}
}

// useTab has app serve tab id and agent take it; request is what tells this taking from another of the same tab.
func useTab(t *testing.T, agent, app *peer, id, request string) {
	t.Helper()
	set := func(n int) {
		result(t, app.call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"%s-%d"`,
			id, 4100+n, token, request, n)))
	}
	result(t, app.call("webtab.serve", `"request_id":"serve-`+request+`"`))
	set(1)
	got := make(chan map[string]any, 1)
	go func() { got <- agent.call("webtab.use", fmt.Sprintf(`"tab":%q,"request_id":"use-%s"`, id, request)) }()
	for app.notice("webtab_user")["agent"] == nil { // an app that had the tab is first told the agent left it
	}
	set(2)
	result(t, <-got)
}

// needLogin has p begin the agent's wait for a login, and returns its answer to come.
func needLogin(t *testing.T, hub *screenpipe.Hub, agent string, p *peer, what string) chan map[string]any {
	t.Helper()
	got := make(chan map[string]any, 1)
	params := fmt.Sprintf(`"source":"browser","for":%q,"request_id":%q`, what, what)
	go func() { got <- p.call("screen.need", params) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if rows := hub.Sources(agent); len(rows) == 1 && rows[0].(map[string]any)["needs_for"] == what {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the wait for %q did not begin: %v", what, hub.Sources(agent))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A tab given away and taken back is another use of it: a login wait of the earlier use is over, not taken for one of this.
func TestALoginWaitDoesNotOutliveItsUseOfATab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
	tabs.Hooks = Hooks{Gone: hub.TabGone}
	agent := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ann), "agent") }
	app := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ""), "founder") }
	a, first, other := agent(), app(), app()
	useTab(t, a, first, "t1", "first")
	old := needLogin(t, hub, ann, agent(), "old")
	useTab(t, a, other, "t2", "away")
	useTab(t, a, first, "t1", "back")
	result(t, other.call("webtab.drop", `"tab":"t2","request_id":"drop"`))
	hub.TabGone(ann) // the news of a tab the agent lost, told late
	select {
	case r := <-old:
		if !strings.Contains(errText(r), "was closed") {
			t.Fatalf("the earlier use's wait: %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the earlier use's wait is still waiting")
	}
}

func TestOwnBrowserLoginEndsWhenAgentTakesTab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
	tabs.Hooks = Hooks{Changed: hub.TabGone}
	agent := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ann), "agent") }
	a, app := agent(), dialPeer(t, tabs, hubServer(d, hub, ""), "founder")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	waiting := needLogin(t, hub, ann, agent(), "sign in")
	useTab(t, a, app, "t1", "first")
	select {
	case r := <-waiting:
		if !strings.Contains(errText(r), "was closed") {
			t.Fatalf("the old browser's wait: %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the old browser's wait is still open")
	}
}

// A login wait made on a tab the agent left for another ends with the loss of that other: no tab is left for it.
func TestALoginWaitOfALeftTabEndsWithTheNextTabsLoss(t *testing.T) {
	var gen atomic.Uint64
	gen.Store(1)
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: func(string) string { return "t" }, TabUse: func(string) uint64 { return gen.Load() }}
	a := dialPeer(t, tabs, hubServer(d, hub, ann), "agent")
	got := make(chan map[string]any, 1)
	go func() { got <- a.call("screen.need", `"source":"browser","for":"sign in","request_id":"n"`) }()
	deadline := time.Now().Add(5 * time.Second)
	for rows := hub.Sources(ann); len(rows) == 0 || rows[0].(map[string]any)["needs"] == nil; rows = hub.Sources(ann) {
		if time.Now().After(deadline) {
			t.Fatal("the login wait did not begin")
		}
		time.Sleep(10 * time.Millisecond)
	}
	gen.Store(0) // the agent moved on to a second tab, and that one went
	hub.TabGone(ann)
	select {
	case r := <-got:
		if !strings.Contains(errText(r), "was closed") {
			t.Fatalf("the wait: %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting")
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

// A login wait is of the tab the agent used when it asked: it ends as the agent takes another tab.
func TestALoginWaitEndsAsTheAgentTakesAnotherTab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
	tabs.Hooks = Hooks{Gone: hub.TabGone}
	agent := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ann), "agent") }
	app := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ""), "founder") }
	a := agent()
	useTab(t, a, app(), "t1", "first")
	left := needLogin(t, hub, ann, agent(), "left")
	useTab(t, a, app(), "t2", "next")
	select {
	case r := <-left:
		if !strings.Contains(errText(r), "was closed") {
			t.Fatalf("the left tab's wait: %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the left tab's wait is still waiting")
	}
	if rows := hub.Sources(ann); len(rows) != 1 || rows[0].(map[string]any)["needs"] != nil {
		t.Fatalf("the wait shown on the new tab: %v", rows)
	}
}

// A person's Open here takes the agent's page with them: its login wait goes on, on the tab the page is on now.
func TestALoginWaitGoesWithThePageOpenedHere(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse}
	tabs.Hooks = Hooks{Gone: hub.TabGone, Moved: hub.TabMoved}
	agent := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ann), "agent") }
	app := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ""), "founder") }
	useTab(t, agent(), app(), "t1", "first")
	early := needLogin(t, hub, ann, agent(), "early")

	here := app()
	set := func(n int) {
		result(t, here.call("webtab.set", fmt.Sprintf(`"tab":"t2","url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"here-%d"`,
			4200+n, token, n)))
	}
	result(t, here.call("webtab.serve", `"request_id":"serve-here"`))
	set(1)
	opened := make(chan map[string]any, 1)
	go func() {
		opened <- here.call("webtab.here", fmt.Sprintf(`"agent":%q,"tab":"t2","request_id":"open-here"`, ann))
	}()
	for here.notice("webtab_user")["agent"] == nil {
	}
	set(2)
	result(t, <-opened)

	later := needLogin(t, hub, ann, agent(), "later")
	select {
	case r := <-early:
		t.Fatalf("the wait as the page moved: %v", r)
	case <-time.After(200 * time.Millisecond):
	}
	result(t, here.call("webtab.drop", `"tab":"t2","request_id":"drop"`))
	for _, got := range []chan map[string]any{early, later} {
		select {
		case r := <-got:
			if !strings.Contains(errText(r), "was closed") {
				t.Fatalf("a wait as the tab goes: %v", r)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("still waiting after the tab went")
		}
	}
}
