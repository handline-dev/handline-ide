package daemon

import (
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// A pass asks every other door when it is the first or came late by either clock, and else only the doors of machines that read down.
func TestAPassAsksEveryDoorWhenFirstOrLateElseOnlyTheDown(t *testing.T) {
	t.Parallel()
	doors := []runner.NodeDoor{{Node: "self"}, {Node: "up"}, {Node: "down"}}
	down := func(node string) bool { return node == "down" }
	asked := func(all bool) []string {
		var got []string
		for _, d := range askDoors(doors, "self", all, down) {
			got = append(got, d.Node)
		}
		return got
	}
	on := AskEvery + time.Second
	for _, c := range []struct {
		name       string
		first      bool
		wall, mono time.Duration
		want       []string
	}{
		{"first pass", true, on, on, []string{"up", "down"}},
		{"on time", false, on, on, []string{"down"}},
		{"late by the wall clock, the monotonic one stopped in a sleep", false, 10 * time.Minute, on, []string{"up", "down"}},
		{"late by the monotonic clock, the wall clock set back", false, -time.Hour, lateAfter + time.Second, []string{"up", "down"}},
		{"just within", false, lateAfter, lateAfter, []string{"down"}},
	} {
		if got := asked(c.first || late(c.wall, c.mono)); !slices.Equal(got, c.want) {
			t.Errorf("%s: asked %v, want %v", c.name, got, c.want)
		}
	}
	if len(doors) != 3 || doors[0].Node != "self" {
		t.Fatalf("askDoors changed its input: %v", doors)
	}
}
