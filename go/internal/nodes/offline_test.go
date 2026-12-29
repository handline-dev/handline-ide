package nodes

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
)

type offlinePlacer struct{ nextOn }

func (offlinePlacer) Held(string) hold.List {
	return hold.List{{Kind: hold.DeviceOffline, Device: "n2", Cause: "offline"}}
}

func TestOfflineUsesTheSessionOrTheNextStartHold(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	if node, ok := r.Offline("bob"); ok {
		t.Fatalf("online session: %q", node)
	}
	r.SetClock(func() time.Time { return now.Add(OfflineAfter + time.Second) })
	if node, ok := r.Offline("bob"); !ok || node != "n1" {
		t.Fatalf("offline session: %q %v", node, ok)
	}
	r.Placer = offlinePlacer{}
	if node, ok := r.Offline("other"); !ok || node != "n2" {
		t.Fatalf("offline next start: %q %v", node, ok)
	}
}
