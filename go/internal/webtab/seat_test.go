package webtab

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// Another person's seat of an agent is given none of the app's web tabs, which hold the owner's sign-ins: each call is refused with the
// plain state gate, on which hl goes to the seat's own browser, and its list is that of no app. The agent and its temp still get the tab.
func TestAPersonsSeatIsGivenNoneOfTheOwnersWebTabs(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	if _, err := d.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	seat, err := team.SeatFor(d, ann, "p2", 1)
	if err != nil || seat == ann {
		t.Fatalf("seat %q %v", seat, err)
	}
	temp, err := team.NewSeat(d, ann, 1)
	if err != nil {
		t.Fatal(err)
	}
	tabs := New()
	tabs.Hooks.Seat = PersonSeats(d)
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	w := dialPeer(t, tabs, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s1"`))
	endpoint := func(n int) string { return fmt.Sprintf("http://127.0.0.1:%d/%s", 4100+n, token) }
	set := func(n int) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"https://example.com/","title":"Mail","endpoint":%q,"request_id":"s%d"`, endpoint(n), n+1)))
	}
	set(1)

	s := dialPeer(t, tabs, server(seat), "agent")
	for _, c := range [][2]string{{"webtab.open", `"url":"https://example.com/","request_id":"o1"`}, {"webtab.use", `"tab":"t1","request_id":"u1"`},
		{"webtab.mine", ``}, {"webtab.release", `"request_id":"r1"`}, {"webtab.close", `"tab":"t1","request_id":"c1"`}} {
		got := s.call(c[0], c[1])
		e, _ := got["error"].(map[string]any)
		data, _ := e["data"].(map[string]any)
		if data["gate"] != "state" || errText(got) != "the app's web tabs are its owner's agents' only" {
			t.Errorf("the seat's %s: %v", c[0], got)
		}
	}
	if got := result(t, s.call("webtab.list", ``)); got["served"] != false || len(got["tabs"].([]any)) != 0 {
		t.Errorf("the seat's list: %v", got)
	}
	here := w.call("webtab.here", fmt.Sprintf(`"agent":%q,"tab":"t1","request_id":"h1"`, seat)) // nor by a person's Open here
	if got := here; !strings.Contains(errText(got), "another person's seat") {
		t.Errorf("the seat's page was opened here: %v", got)
	}
	select {
	case m := <-w.notices:
		t.Fatalf("the app was told of the seat: %v", m)
	default:
	}

	for i, agent := range []string{temp, ann} {
		p := dialPeer(t, tabs, server(agent), "agent")
		if got := result(t, p.call("webtab.list", ``)); got["served"] != true || len(got["tabs"].([]any)) != 1 {
			t.Fatalf("%s's list: %v", agent, got)
		}
		used := make(chan map[string]any, 1)
		go func() { used <- p.call("webtab.use", `"tab":"t1","request_id":"u1"`) }()
		if u := w.notice("webtab_user"); u["agent"] != agent {
			t.Fatalf("user notice: %v", u)
		}
		set(2 + 2*i)
		if got := result(t, <-used); got["endpoint"] != endpoint(2+2*i) {
			t.Fatalf("%s's use: %v", agent, got)
		}
		result(t, p.call("webtab.release", `"request_id":"r1"`))
		if u := w.notice("webtab_user"); u["agent"] != nil {
			t.Fatalf("release notice: %v", u)
		}
	}
}
