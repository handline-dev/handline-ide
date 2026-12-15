package leases

import (
	"testing"

	"github.com/handline/handline/go/scheduler/procload"
)

func TestAPortLeaseIsAFreePortTheSystemGivesAndNoneWaits(t *testing.T) {
	m := &Manager{Now: func() int64 { return 1000 }}
	a, err := m.Take(nil, Port, "a", false, 7, long)
	if err != nil || a.Port < 1 {
		t.Fatalf("a: %+v %v", a, err)
	}
	if p := pool(m, Port); p.Max != 0 {
		t.Fatalf("a pool of ports has no limit: %+v", p)
	}
}

func TestHeldPortLeasesMatchNoProcessAndTheCheckGoesOn(t *testing.T) {
	m := &Manager{Now: func() int64 { return 1000 }}
	a, err := m.Take(nil, Port, "a", true, 0, long)
	if err != nil {
		t.Fatal(err)
	}
	m.Check([]procload.Proc{{PID: 9, Agent: "a", Cmd: "node server.js"}})
	if p := pool(m, Port); len(p.Held) != 1 || p.Held[0].Port != a.Port {
		t.Fatalf("%+v", p)
	}
}
