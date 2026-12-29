package daemon

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
)

// A failed move's row can still be running on the board another machine takes over from: its stop_sharing is not that move's.
func TestOnlyTheMoveThatHappenedStopsTheOldMainComputerSharing(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	facts := map[string]any{"from": "n-old", "stop_sharing": true}
	if _, _, err := actions.Begin(d.db, actions.KindMakeMain, "n-other", "", "taking over", facts, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if stopped, err := endMakeMain(d.db, d.nodes.Self, "n-old", time.Now()); err != nil || stopped != "" {
		t.Fatalf("stopped %q sharing for another machine's move: %v", stopped, err)
	}
	if _, _, err := actions.Begin(d.db, actions.KindMakeMain, d.nodes.Self, "", "taking over", facts, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if stopped, err := endMakeMain(d.db, d.nodes.Self, "n-old", time.Now()); err != nil || stopped != "n-old" {
		t.Fatalf("the move to this machine stopped %q sharing: %v", stopped, err)
	}
}
