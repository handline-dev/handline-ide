package daemon

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
)

// A lent machine that goes quiet past OfflineAfter writes nothing, yet the nodes topic is told once that it is down, and once that it is
// up again at its next heartbeat; a look that finds nothing turned tells nothing.
func TestALentMachineGoingQuietTellsNodesChangedOnce(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	clock := &fakeClock{at: time.Now()}
	d.nodes.SetClock(clock.now)
	for range 2 {
		if d.checkUp() {
			t.Fatal("told with nothing turned")
		}
	}
	told := func() (n int) {
		if err := d.db.QueryRow("SELECT COUNT(*) FROM stream_log WHERE type = 'nodes.changed'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := told()
	clock.add(nodes.OfflineAfter + time.Second)
	if !d.checkUp() || told() == before {
		t.Fatal("the box went offline and nothing was told")
	}
	if d.checkUp() {
		t.Fatal("told twice for one turn")
	}
	d.nodes.Hear("n-box", runner.Beat{Version: "v0"}, clock.now())
	if !d.checkUp() {
		t.Fatal("the box came back and nothing was told")
	}
}
