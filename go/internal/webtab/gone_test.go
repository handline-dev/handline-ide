package webtab

import (
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// openedFor is a served app and a tab it opened for ann, through ann's first session (a), whose endpoint is the second.
func openedFor(t *testing.T) (tabs *Tabs, w, a *peer, ann string, server func(string) *rpc.Server) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann = teamtest.Key(t, home, "gp/ann")
	tabs = New()
	server = func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	w = dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s1"`))
	a = dialPeer(t, tabs, server(ann), "agent")
	opened := make(chan map[string]any, 1)
	go func() { opened <- a.call("webtab.open", `"url":"https://example.com/","request_id":"o1"`) }()
	ask := w.notice("webtab_open")
	set := func(n int, extra string) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"https://example.com/","title":"","endpoint":"http://127.0.0.1:%d/%s"%s,"request_id":"s%d"`,
			4100+n, token, extra, n+1)))
	}
	set(1, fmt.Sprintf(`,"open":%q`, ask["open"]))
	w.notice("webtab_user")
	set(2, "")
	if got := result(t, <-opened); got["tab"] != "t1" {
		t.Fatalf("open: %v", got)
	}
	return tabs, w, a, ann, server
}

// quiet fails on any notice the app is sent within a moment.
func quiet(t *testing.T, w *peer, when string) {
	t.Helper()
	select {
	case m := <-w.notices:
		t.Fatalf("%s the app was told %v", when, m)
	case <-time.After(100 * time.Millisecond):
	}
}

// A dropped connection is no session's end: the tab stays open on its page, and the agent's next connection has it.
func TestAWebTabOutlivesTheSessionThatOpenedIt(t *testing.T) {
	tabs, w, a, ann, server := openedFor(t)
	a.cl.Close()
	quiet(t, w, "after the session ended")
	next := dialPeer(t, tabs, server(ann), "agent")
	got := result(t, next.call("webtab.mine", ``))
	if got["tab"] != "t1" || got["endpoint"] != fmt.Sprintf("http://127.0.0.1:4102/%s", token) {
		t.Fatalf("the next session's tab: %v", got)
	}
	if got := result(t, next.call("webtab.open", `"request_id":"o2"`)); got["tab"] != "t1" {
		t.Fatalf("the next session's open: %v", got)
	}
	quiet(t, w, "after the next session took it up")
}

// A retired agent's tab closes, unless a person holds or watches its page: then it stays open, nobody's.
func TestARetiredAgentsTabClosesUnlessAPersonHasIt(t *testing.T) {
	for _, person := range []string{"", "holds", "watches"} {
		t.Run("person "+person, func(t *testing.T) {
			tabs, w, _, ann, _ := openedFor(t)
			switch person {
			case "holds":
				result(t, w.call("webtab.held", `"tab":"t1","request_id":"h1"`))
			case "watches":
				if _, err := tabs.Watch(ann, func(screenpipe.Frame) {}, func() {}, nil); err != nil {
					t.Fatal(err)
				}
				if n := w.notice("webtab_watch"); n["on"] != true {
					t.Fatalf("watch: %v", n)
				}
			}
			tabs.Gone(ann)
			if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != nil {
				t.Fatalf("user notice: %v", u)
			}
			if person == "" {
				if c := w.notice("webtab_close"); c["tab"] != "t1" {
					t.Fatalf("close notice: %v", c)
				}
				return
			}
			if person == "watches" {
				if n := w.notice("webtab_watch"); n["on"] != false {
					t.Fatalf("watch end: %v", n)
				}
			}
			quiet(t, w, "with a person on the page")
			if _, _, ok := tabs.Mine(ann); ok || len(tabs.List()) != 1 {
				t.Fatalf("after the retire: mine %v, tabs %v", ok, tabs.List())
			}
		})
	}
}

// A session's end lets go of the agent's tab and leaves its closing to the app, which knows whether a person has it open in a window.
func TestASessionsEndLetsGoOfItsTabWithoutClosingIt(t *testing.T) {
	tabs, w, _, ann, server := openedFor(t)
	tabs.Ended(ann)
	if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != nil {
		t.Fatalf("user notice: %v", u)
	}
	quiet(t, w, "after the session ended")
	if _, _, ok := tabs.Mine(ann); ok || len(tabs.List()) != 1 {
		t.Fatalf("after the end: mine %v, tabs %v", ok, tabs.List())
	}
	next := dialPeer(t, tabs, server(ann), "agent")
	rows := result(t, next.call("webtab.list", ``))["tabs"].([]any)
	if row := rows[0].(map[string]any); row["user"] != nil || row["opened_by"] != nil {
		t.Fatalf("the tab after the end: %v", row)
	}
	tabs.Ended(ann)
	quiet(t, w, "after a second end")
}
