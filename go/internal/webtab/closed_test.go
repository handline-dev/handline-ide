package webtab

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// the person closing an agent's web tab refuses its verbs until it opens, picks or lets go of one; a drop that is no close refuses none.
func TestAnAgentIsToldThePersonClosedItsWebTab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann", "gp/bob")
	ann, bob := teamtest.Key(t, home, "gp/ann"), teamtest.Key(t, home, "gp/bob")
	tabs := New()
	tabs.Wait = time.Second
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	a, b := dialPeer(t, tabs, server(ann), "agent"), dialPeer(t, tabs, server(bob), "agent")
	w := dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s0"`))
	n := 0
	set := func(tab string) {
		n++
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`, tab, 4100+n, token, n)))
	}
	take := func(p *peer, tab string) {
		set(tab)
		got := make(chan map[string]any, 1)
		go func() { got <- p.call("webtab.use", fmt.Sprintf(`"tab":%q,"request_id":"u%s"`, tab, tab)) }()
		w.notice("webtab_user")
		set(tab)
		result(t, <-got)
	}

	take(a, "t1")
	result(t, w.call("webtab.drop", `"tab":"t1","closed":true,"request_id":"d1"`))
	got := a.call("webtab.mine", ``)
	if !strings.Contains(errText(got), "the person closed your web tab") || got["error"].(map[string]any)["data"].(map[string]any)["gate"] != ErrClosedGate {
		t.Fatalf("ann after the close: %v", got)
	}
	if got := result(t, b.call("webtab.mine", ``)); got["endpoint"] != nil {
		t.Fatalf("bob is not told: %v", got)
	}
	take(a, "t2") // a pick ends it
	if got := result(t, a.call("webtab.mine", ``)); got["tab"] != "t2" {
		t.Fatalf("ann's pick: %v", got)
	}

	result(t, w.call("webtab.drop", `"tab":"t2","closed":true,"request_id":"d2"`))
	result(t, a.call("webtab.release", `"request_id":"r1"`)) // its own browser, shown, ends it too
	if got := result(t, a.call("webtab.mine", ``)); got["endpoint"] != nil {
		t.Fatalf("ann after letting go: %v", got)
	}

	take(b, "t3")
	result(t, w.call("webtab.drop", `"tab":"t3","request_id":"d3"`)) // the app quit or the page went: no close by the person
	if got := result(t, b.call("webtab.mine", ``)); got["endpoint"] != nil {
		t.Fatalf("bob after a plain drop: %v", got)
	}
}
