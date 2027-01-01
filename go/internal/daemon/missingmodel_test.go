package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/store"
)

// A turn refused for its model stops the agent with the reason; one the agent has started again since does not.
func TestATurnRefusedForItsModelStopsTheAgentWithTheReason(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	q, err := store.Open(filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	refused := func(agent string) {
		if err := sessiontest.Set(q, agent, states.Idle, 0, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := db.AddEvent(q, agent, "StopFailure", db.KV{K: "error", V: "model_not_found"}, db.KV{K: "error_details", V: "the vendor's words"}); err != nil {
			t.Fatal(err)
		}
	}
	refused("stopped")
	refused("again")
	if _, err := db.AddEvent(q, "again", "UserPromptSubmit"); err != nil {
		t.Fatal(err)
	}
	for _, agent := range []string{"stopped", "again"} {
		if err := stopOnMissingModel(q, home, agent); err != nil {
			t.Fatal(err)
		}
	}
	row, err := db.GetAgentState(q, "stopped")
	if err != nil || row.State != states.Stalled || row.StopKind.String != "model" || row.StopFactsMap()["why"] != "the vendor's words" {
		t.Fatalf("not stopped for its model: %v %+v", err, row)
	}
	if row, err := db.GetAgentState(q, "again"); err != nil || row.StopKind.Valid {
		t.Fatalf("stopped for a turn before its newest: %v %+v", err, row)
	}
}
