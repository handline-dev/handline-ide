package screenpipe

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// memberNet pairs the token "t" as a device of person p2.
type memberNet struct{}

func (memberNet) Know(token string) (bool, error) { return token == "t", nil }
func (memberNet) Login(token, _ string, _ func()) (string, string, string, func(), bool, error) {
	return "d2", "laptop", "p2", func() {}, token == "t", nil
}
func (memberNet) Live(string) bool  { return true }
func (memberNet) Owner(string) bool { return false }

// An agent's screen is its seat's: a member watching, taking, typing at, giving back and closing another person's agent's browser reaches
// their own seat of it, and the agent itself once it is theirs.
func TestAMemberUsesOnlyTheScreensOfTheirOwnSeats(t *testing.T) {
	w := newWorld(t)
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)", "INSERT INTO agents(id, name, workspace, owner, created_at) VALUES(1, 'ann', 1, 'p1', 0)"} {
		if _, err := w.founder.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	s := rpc.NewServer(auth{}, "x", w.founder.Schema, "local", func(string, ...any) {})
	s.DB, s.Net = w.founder.DB, memberNet{}
	s.SessionGate = func(caller, agent string) (string, error) { return requestref.SessionSeat(s.DB, caller, agent) }
	w.hub.Register(s)
	kim := dialHello(t, s, `"client":"t","protocol":1,"token":"t"`)
	calls := []struct{ method, params string }{
		{"screen.attach", `"agent":"a1","source":"browser"`},
		{"screen.take", `"agent":"a1","source":"browser","request_id":"k1-%d"`},
		{"screen.input", `"agent":"a1","source":"browser","event":{"type":"key","key":"a"},"request_id":"k2-%d"`},
		{"screen.close", `"agent":"a1","source":"browser","request_id":"k4-%d"`},
	}
	params := func(p string, round int) string {
		if strings.Contains(p, "%d") {
			return fmt.Sprintf(p, round)
		}
		return p
	}
	gate := func(r map[string]any) string {
		e, _ := r["error"].(map[string]any)
		d, _ := e["data"].(map[string]any)
		g, _ := d["gate"].(string)
		return g
	}
	for _, c := range calls {
		if got := gate(kim.call(c.method, params(c.params, 1))); got == "owner" || got == "role" {
			t.Errorf("%s on another person's agent: gate %q", c.method, got)
		}
	}
	var seats int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM agents WHERE hired_from = 'a1' AND owner = 'p2'").Scan(&seats); err != nil || seats != 1 {
		t.Fatalf("Kim has %d seats of ann (%v), want 1", seats, err)
	}
	if _, err := s.DB.Exec("UPDATE agents SET owner = 'p2' WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	for _, c := range calls {
		if got := gate(kim.call(c.method, params(c.params, 2))); got == "owner" || got == "role" {
			t.Errorf("%s on Kim's own agent: gate %q", c.method, got)
		}
	}
}

// A member watching another person's agent watches their seat of it, and is told of it under the agent's key they named: its frames,
// holder and end; their detach by that key ends the seat's watch.
func TestAMemberWatchingASeatIsToldUnderTheAgentTheyNamed(t *testing.T) {
	w := newWorld(t)
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)", "INSERT INTO agents(id, name, workspace, owner, created_at) VALUES(1, 'ann', 1, 'p1', 0)"} {
		if _, err := w.founder.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	w.hub.Open = func(string, string) (Source, error) { return w.src, nil }
	s := rpc.NewServer(auth{}, "x", w.founder.Schema, "local", func(string, ...any) {})
	s.DB, s.Net = w.founder.DB, memberNet{}
	s.SessionGate = func(caller, agent string) (string, error) { return requestref.SessionSeat(s.DB, caller, agent) }
	w.hub.Register(s)
	kim := dialHello(t, s, `"client":"t","protocol":1,"token":"t"`)
	if r := kim.call("screen.attach", `"agent":"a1","source":"browser"`); r["error"] != nil || r["result"].(map[string]any)["agent"] != "a1" {
		t.Fatalf("attach: %v", r)
	}
	var seat string
	if err := s.DB.QueryRow("SELECT 'a' || id FROM agents WHERE hired_from = 'a1' AND owner = 'p2'").Scan(&seat); err != nil {
		t.Fatal(err)
	}
	w.hub.mu.Lock()
	_, onSeat := w.hub.chans[key{seat, "browser"}]
	w.hub.mu.Unlock()
	if !onSeat {
		t.Fatalf("Kim does not watch her seat %s", seat)
	}
	w.src.send("next")
	if f := kim.notice("screen_frame", 0); f["agent"] != "a1" {
		t.Errorf("frame told as %v", f["agent"])
	}
	kim.call("screen.take", `"agent":"a1","source":"browser","request_id":"k1"`)
	if n := kim.notice("screen_holder", 0); n["agent"] != "a1" {
		t.Errorf("holder told as %v", n["agent"])
	}
	if r := kim.call("screen.detach", `"agent":"a1","source":"browser"`); r["error"] != nil {
		t.Fatalf("detach: %v", r)
	}
	w.hub.mu.Lock()
	_, onSeat = w.hub.chans[key{seat, "browser"}]
	w.hub.mu.Unlock()
	if _, stopped, _ := w.src.counts(); onSeat || stopped != 1 {
		t.Errorf("after detach: still watched %v, source stopped %d times", onSeat, stopped)
	}
}
