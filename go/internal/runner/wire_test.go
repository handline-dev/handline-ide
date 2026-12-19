package runner

import (
	"os"
	"strconv"
	"testing"
)

// Two builds work together while each one's Wire is at least the other's MinWire, whichever side is newer; raising MinWire past a
// peer's Wire parts them, and a build too old to say its Wire (0) meets none.
func TestWiresMeetWhileEachIsAtLeastTheOthersFloor(t *testing.T) {
	for _, c := range []struct {
		aWire, aMin, bWire, bMin int
		meet                     bool
	}{
		{1, 1, 1, 1, true},
		{3, 1, 2, 1, true},  // an older runner within the master's window
		{2, 1, 3, 1, true},  // a newer runner that still serves the master
		{3, 3, 2, 1, false}, // the master raised its floor past the runner
		{2, 1, 3, 3, false}, // the runner's floor is past the master
		{1, 1, 0, 0, false}, // a runner too old to say its wire
	} {
		if got := meet(c.aWire, c.aMin, c.bWire, c.bMin); got != c.meet {
			t.Errorf("%+v: meet %v", c, got)
		}
		if got := meet(c.bWire, c.bMin, c.aWire, c.aMin); got != c.meet {
			t.Errorf("%+v the other way: meet %v", c, got)
		}
	}
	if MinWire > Wire || !Compatible(Wire, MinWire) {
		t.Fatalf("Wire %d, MinWire %d: a build meets its own", Wire, MinWire)
	}
}

// This build's Wire is never below the newest release's (tools/skew.sh sets HANDLINE_SKEW_WIRE from it): a wire only goes up.
func TestWireIsNotBelowTheLastReleases(t *testing.T) {
	v := os.Getenv("HANDLINE_SKEW_WIRE")
	if v == "" {
		t.Skip("HANDLINE_SKEW_WIRE is not set: tools/check.sh --group skew reads it from the newest release")
	}
	last, err := strconv.Atoi(v)
	if err != nil {
		t.Fatalf("HANDLINE_SKEW_WIRE: %v", err)
	}
	if Wire < last {
		t.Fatalf("Wire %d is below the newest release's %d", Wire, last)
	}
}
