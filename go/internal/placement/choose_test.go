package placement

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

// A task with no kept device goes down one list: its person's unshared devices put first, the shared ones, their other unshared ones.
// The master m0 holds the workspace and is p1's own, not shared; r1 is the other device.
func TestATaskGoesDownItsPersonsListOfDevices(t *testing.T) {
	const (
		shared, own, teammates = "shared", "own", "teammate's"
		free, busy, offline    = "free", "busy", "offline"
	)
	for _, at := range []struct {
		name               string
		home, other        string // m0's and r1's own_tasks, "" for none set
		otherIs, otherLoad string
		homeBusy           bool
		want               string // where it starts, or the kind that holds it
		kept               string // the task's device after
	}{
		{"a shared device goes before the person's own on the default", "", "", shared, free, false, "r1", "r1"},
		{"own put first goes before a shared one", config.OwnTasksFirst, "", shared, free, false, "m0", "m0"},
		{"shared busy: own on the default", "", "", shared, busy, false, "m0", "m0"},
		{"shared offline: own on the default", "", "", shared, offline, false, "m0", "m0"},
		{"own put first is busy: the shared one", config.OwnTasksFirst, "", shared, free, true, "r1", "r1"},
		{"own only when picked: never by itself", config.OwnTasksPicked, "", shared, busy, false, string(hold.DevicesBusy), ""},
		{"a shared device's choice counts for nothing", "", config.OwnTasksPicked, shared, free, false, "r1", "r1"},
		{"none shared: the workspace's own machine, not kept", "", "", teammates, free, false, "m0", ""},
		{"none shared, the workspace's busy: another of theirs", "", "", own, free, true, "r1", "r1"},
		{"a teammate's unshared device is never taken", "", "", teammates, free, true, string(hold.DevicesBusy), ""},
		{"all only when picked", config.OwnTasksPicked, config.OwnTasksPicked, own, free, false, string(hold.DevicesPicked), ""},
		{"own offline and own busy", "", "", own, offline, true, string(hold.DevicesBusy), ""},
	} {
		t.Run(at.name, func(t *testing.T) {
			p, here, hear := rig(t)
			p.Copies = copied{}
			storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
			for node, choice := range map[string]string{"m0": at.home, "r1": at.other} {
				storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = NULLIF(?, '') WHERE id = ?", choice, node)
			}
			shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareOff, Person: "p1"}}
			switch at.otherIs {
			case shared:
				shares["r1"] = nodes.Share{Mode: config.ShareTeam, Person: "p2"}
			case teammates:
				shares["r1"] = nodes.Share{Mode: config.ShareOff, Person: "p2"}
			}
			p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
			working(t, p, "")
			if at.homeBusy {
				working(t, p, "m0")
				here.CPU = 95
			}
			switch at.otherLoad {
			case busy:
				hear("r1", heard{cpu: 95})
				storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a8', 'RUNNING', 1, 'r1')")
			case offline:
				unheard(p)
			}
			node, why := p.Where("bob")
			got := node
			if !why.None() {
				got = string(why.Kind)
			} else if node == "" {
				got = "m0"
			}
			if got != at.want {
				t.Errorf("starts %q (%s), want %q", got, why.Text(), at.want)
			}
			var kept string
			if err := p.DB.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = 1").Scan(&kept); err != nil || kept != at.kept {
				t.Errorf("kept %q %v, want %q", kept, err, at.kept)
			}
		})
	}
}

// With no device of their own and none shared with them, the reason says so; a force start passes the limit of a busy one and keeps it.
func TestAPersonWithNoDeviceWaitsAndAForceStartPassesBusy(t *testing.T) {
	p, here, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	person := "p2"
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: person}, nil }
	if held := p.Held("bob"); held.First().Kind != hold.DevicesClosed {
		t.Fatalf("no device is open: %q", held.Text())
	}
	person, here.CPU = "p1", 95
	working(t, p, "m0")
	unheard(p)
	if held := p.Held("bob"); held.Text() != busyText("every device is busy") {
		t.Fatalf("busy: %q", held.Text())
	}
	p.Passes = func(string) bool { return true }
	if node, held := p.Where("bob"); node != "" || !held.None() {
		t.Fatalf("a person's pass: %q %q", node, held)
	}
}

// copied is a workspace every device holds.
type copied struct{}

func (copied) Holds(int64, string) bool  { return true }
func (copied) Copyable(int64) string     { return "" }
func (copied) Wait(int64, string) string { return "" }

// unheard lets the runners' heartbeats go stale: they are offline.
func unheard(p *Placer) {
	later := time.Now().Add(nodes.OfflineAfter + time.Second)
	p.Reg.SetClock(func() time.Time { return later })
}

// A workspace that cannot be copied has only the devices that hold it: with its own busy, the task waits for it.
func TestAWorkspaceThatCannotBeCopiedWaitsForTheDeviceThatHoldsIt(t *testing.T) {
	p, here, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil }
	working(t, p, "m0")
	here.CPU = 95
	if held := p.Held("bob"); held.Text() != busyText("every device is busy") {
		t.Fatalf("held: %q", held.Text())
	}
}
