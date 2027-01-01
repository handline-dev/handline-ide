package compose

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
)

// held_on names the other machine an agent's session is on, with since when it was last heard once it has been down OfflineAfter (State).
func TestHeldOnNamesTheMachineAndSinceWhenItIsSilent(t *testing.T) {
	p, _, _, home := wired(t)
	alice := teamtest.Key(t, home, "alice")
	reg := nodes.New(p.db, home)
	reg.Self = "m0"
	if v := p.heldOn(reg, alice); v != nil {
		t.Fatalf("no terminal: %v", v)
	}
	if err := sessionstate.Terminal(p.db, alice, "m0:%3", ""); err != nil {
		t.Fatal(err)
	}
	reg.SetClock(func() time.Time { return time.Now().Add(nodes.OfflineAfter + time.Second) })
	if v := p.heldOn(reg, alice).(map[string]any); v["silent_since"] != nil {
		t.Fatalf("this machine is never silent: %v", v)
	}
	reg.SetClock(time.Now)
	if err := sessionstate.Terminal(p.db, alice, "n1:%3", ""); err != nil {
		t.Fatal(err)
	}
	if v := p.heldOn(reg, alice).(map[string]any); v["silent_since"] != nil || v["node"] != "n1" {
		t.Fatalf("silent a moment: %v", v)
	}
	reg.SetClock(func() time.Time { return time.Now().Add(nodes.OfflineAfter + time.Second) })
	if v := p.heldOn(reg, alice).(map[string]any); v["silent_since"] == nil || v["node"] != "n1" {
		t.Fatalf("the view of a silent machine: %v", v)
	}
}
