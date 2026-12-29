package nodes

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

// A machine is gone while it is set to Off or has been offline long; dropping a session there removes its row, so the runner's later
// calls for the agent are refused.
func TestAGoneMachineHasItsSessionDropped(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	if why := r.Gone("n1"); why != "" {
		t.Fatalf("up: %q", why)
	}
	r.SetClock(func() time.Time { return now.Add(OfflineAfter + time.Minute) })
	if why := r.Gone("n1"); why != "offline" {
		t.Fatalf("offline: %q", why)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET working = 0 WHERE id = 'n1'")
	if why := r.Gone("n1"); why != "offline" {
		t.Fatalf("offline wins over Off, a machine that cannot answer: %q", why)
	}
	r.SetClock(func() time.Time { return now })
	storetest.Exec(t, r.DB, "UPDATE nodes SET working = 0 WHERE id = 'n1'")
	if why := r.Gone("n1"); why != "set to Off" {
		t.Fatalf("off: %q", why)
	}
	if err := r.DropSession("bob", "n1"); err != nil {
		t.Fatal(err)
	}
	if on, _ := r.SessionNode("bob"); on != "" {
		t.Fatalf("its session is forgotten: %q", on)
	}
	if err := r.onNode("bob", "n1"); err == nil {
		t.Fatal("the runner's calls for it are refused")
	}
}
