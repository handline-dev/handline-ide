package screenpipe

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// memberNet pairs the token "t" as a device of person p2.
type memberNet struct{}

func (memberNet) Know(token string) (bool, error) { return token == "t", nil }
func (memberNet) Login(token, _ string, _ func()) (string, string, string, func(), bool, error) {
	return "d2", "laptop", "p2", func() {}, token == "t", nil
}
func (memberNet) Live(string) bool { return true }

// An agent's screen is its seat's: a member watching, taking, typing at, giving back and closing another person's agent's browser reaches
// their own seat of it, and the agent itself once it is theirs.
func TestAMemberUsesOnlyTheScreensOfTheirOwnSeats(t *testing.T) {
	w := newWorld(t)
	for _, q := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)", "INSERT INTO agents(id, name, workspace, owner, created_at) VALUES(1, 'ann', 1, 'p1', 0)"} {
		if _, err := w.founder.DB.Exec(q); err != nil {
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
		{"screen.give_back", `"agent":"a1","source":"browser","request_id":"k3-%d"`},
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
