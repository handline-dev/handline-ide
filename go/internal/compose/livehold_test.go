package compose

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

// A session left on a device that went away holds its agent's work there, since when the device was last there.
func TestAnAgentIsHeldByTheOfflineDeviceItsSessionIsOn(t *testing.T) {
	p, _, _, _ := wired(t)
	reg := nodes.New(p.db, p.home)
	reg.Self = "main"
	later := time.Now().Add(time.Hour)
	reg.SetClock(func() time.Time { return later })
	cfg := cfgOf(p)
	cfg.Nodes = reg
	alice := teamtest.Key(t, p.home, "alice")
	storetest.Exec(t, p.db, "INSERT INTO nodes(id, joined_at) VALUES('n2', 1)")
	storetest.Exec(t, p.db, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'n2', 'h', 1)", alice)
	got := p.liveHold(cfg, alice)
	if got.Kind != hold.DeviceOffline || got.Device != "n2" || got.Since == 0 {
		t.Fatalf("held by %+v", got)
	}
}
