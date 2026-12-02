package webtab

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// page is an agent's own browser, with nothing to show.
type page struct{}

func (page) Start(frame func(screenpipe.Frame), _ func()) error {
	frame(screenpipe.Frame{JPEG: []byte("x"), Width: 1, Height: 1})
	return nil
}
func (page) Stop()                        {}
func (page) Input(screenpipe.Input) error { return nil }
func (page) Release() error               { return nil }

// hubServer is a server for agent ("" the founder) with the screen hub's methods.
func hubServer(d *sql.DB, hub *screenpipe.Hub, agent string) *rpc.Server {
	s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	s.DB = d
	hub.Register(s)
	return s
}

// A person who takes the agent's own browser while a web tab is being given to it keeps that hold, though the tab is let go of: it ends
// only when they give it back, and the agent may then use the tab.
func TestAHoldOfTheOwnBrowserOutlivesATabLetGoOf(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs, hub := New(), &screenpipe.Hub{Open: func(string, string) (screenpipe.Source, error) { return page{}, nil }}
	tabs.Hooks = Hooks{Hold: hub.HoldTab, Held: hub.HeldTab,
		Continue: func(agent, _ string) error { return hub.GiveBackTab(agent, page{}.Release) },
		Unhold:   func(agent string) { _ = hub.GiveBackTab(agent, nil) }}
	server := func(agent string) *rpc.Server { return hubServer(d, hub, agent) }
	a, w, p := dialPeer(t, tabs, server(ann), "agent"), dialPeer(t, tabs, server(""), "founder"), dialPeer(t, tabs, server(""), "founder")
	set := func(n int) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`, 4100+n, token, n)))
	}
	use := func(id string) chan map[string]any {
		got := make(chan map[string]any, 1)
		go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"`+id+`"`) }()
		if u := w.notice("webtab_user"); u["agent"] != ann {
			t.Fatalf("user: %v", u)
		}
		return got
	}
	on := fmt.Sprintf(`"agent":%q,"source":"browser"`, ann)
	read := func() string { return errText(a.call("screen.act", `"source":"browser","kind":"read"`)) }
	result(t, w.call("webtab.serve", `"request_id":"s"`))
	set(1)
	result(t, p.call("screen.attach", on))
	got := use("u1")
	result(t, p.call("screen.take", on+`,"request_id":"t"`))
	set(2)
	if m := <-got; !strings.Contains(errText(m), "has the page") || tabs.Tab(ann) != "" {
		t.Fatalf("the give: %v, ann's tab %q", m, tabs.Tab(ann))
	}
	if u := w.notice("webtab_user"); u["agent"] != nil {
		t.Fatalf("user: %v", u)
	}
	if why := read(); !strings.Contains(why, "has the page") {
		t.Fatalf("letting go of the tab ended the hold of the own browser: %q", why)
	}
	result(t, p.call("screen.give_back", on+`,"request_id":"g"`))
	if why := read(); why != "" {
		t.Fatalf("given back: %q", why)
	}
	got = use("u2")
	set(3)
	if result(t, <-got)["tab"] != "t1" {
		t.Fatal("the tab was not given after the give-back")
	}
}
