package compose

import (
	"github.com/handline/handline/go/data/states/statestest"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/storetest"
)

// As the daemon starts, a start or wake stall is cleared as agent.unstall clears it, with one event each; every other kind stays.
func TestTheDaemonStartClearsStartAndWakeStallsOnly(t *testing.T) {
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	kinds := map[string]verdict.StuckKind{"s": verdict.StuckStart, "w": verdict.StuckWake, "l": verdict.StuckLogin,
		"t": verdict.StuckTrust, "dl": verdict.StuckDialog}
	for agent, kind := range kinds {
		if err := statestest.Stalled(d, agent, string(kind), "stalled: "+string(kind), nil); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec("UPDATE agent_state SET stop_tries = 3 WHERE agent = ?", agent); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // a second start finds nothing left to clear
		if err := RetryStopsAtStart(d, t.Logf); err != nil {
			t.Fatal(err)
		}
	}
	for agent, kind := range kinds {
		row, err := db.GetAgentState(d, agent)
		if err != nil {
			t.Fatal(err)
		}
		_, payload, evented, err := db.LastEvent(d, agent, "stall_retried")
		if err != nil {
			t.Fatal(err)
		}
		if kind == verdict.StuckStart || kind == verdict.StuckWake {
			// The stop stays, its next try due now: only a start that took ends it.
			if row.State != states.Queued || row.StopKind.String != string(kind) || row.StopTries != 3 || !row.StopRetryAt.Valid {
				t.Errorf("%s: not set to retry: %s %q failed %d retry %v", agent, row.State, row.StopKind.String, row.StopTries, row.StopRetryAt)
			}
			if !evented || payload["kind"] != string(kind) || payload["detail"] != "3 stalled: "+string(kind) {
				t.Errorf("%s: event %v %v", agent, evented, payload)
			}
			continue
		}
		if row.State != states.Stalled || row.StopKind.String != string(kind) || row.StopTries != 3 || evented {
			t.Errorf("%s: touched: %s %q failed %d event %v", agent, row.State, row.StopKind.String, row.StopTries, evented)
		}
	}
	var n int
	if err := d.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'stall_retried'").Scan(&n); err != nil || n != 2 {
		t.Fatalf("stall_retried events: %d %v", n, err)
	}
}
