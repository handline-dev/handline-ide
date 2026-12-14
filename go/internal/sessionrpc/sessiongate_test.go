package sessionrpc

import (
	"fmt"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team"
)

// Starting, waking, restarting, compacting, parking and stopping an agent's session, opening its terminal and reading or stopping its
// background jobs act, for a member, on their own seat of another person's agent, and on the agent itself once they own it.
func TestAMemberRunsOnlyTheirOwnSeatsSession(t *testing.T) {
	r, _, _ := jobsRig(t, nil)
	var ran []string
	r.e.Running = func(agent string) []RunningJob { ran = append(ran, agent); return nil }
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kim := r.dialMember("p2")
	calls := []struct {
		method string
		params map[string]any
	}{
		{"session.start", map[string]any{}},
		{"session.wake", map[string]any{}},
		{"session.restart", map[string]any{}},
		{"session.compact", map[string]any{}},
		{"session.park", map[string]any{}},
		{"session.stop", map[string]any{"mode": "close"}},
		{"agent.open_terminal", map[string]any{}},
		{"agent.jobs", map[string]any{}},
		{"agent.job.stop", map[string]any{"job": "j1"}},
		{"agent.jobs.stop", map[string]any{}},
	}
	n := 0
	call := func(method string, params map[string]any) map[string]any {
		n++
		p := map[string]any{"agent": "ann", "request_id": rid(fmt.Sprint("g", n))}
		for k, v := range params {
			p[k] = v
		}
		return kim.call(method, p)
	}
	for _, c := range calls {
		if got := refused(call(c.method, c.params)); got == "owner" || got == "role" {
			t.Errorf("%s on another person's agent: gate %q", c.method, got)
		}
	}
	_, seat, err := team.FindSeat(r.e.DB, r.ann, "p2")
	if err != nil || seat == "" || seat == r.ann || len(ran) == 0 || slices.ContainsFunc(ran, func(a string) bool { return a != seat }) {
		t.Fatalf("Kim's jobs were read of %v, want her seat %q (%v)", ran, seat, err)
	}
	if _, err := r.e.DB.Exec("UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", r.ann); err != nil {
		t.Fatal(err)
	}
	ran = nil
	for _, c := range calls {
		if got := refused(call(c.method, c.params)); got == "owner" || got == "role" {
			t.Errorf("%s on Kim's own agent: gate %q", c.method, got)
		}
	}
	if len(ran) == 0 || slices.ContainsFunc(ran, func(a string) bool { return a != r.ann }) {
		t.Fatalf("on her own agent Kim's jobs were read of %v, want %s", ran, r.ann)
	}
}
