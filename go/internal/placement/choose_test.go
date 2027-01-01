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
		{"solo goes before a shared one", config.OwnTasksSolo, "", shared, free, false, "m0", ""},
		{"shared busy: own on the default", "", "", shared, busy, false, "m0", "m0"},
		{"shared offline: own on the default", "", "", shared, offline, false, "m0", "m0"},
		{"solo busy: waits", config.OwnTasksSolo, "", shared, free, true, string(hold.CPULimit), ""},
		{"standby never runs by itself", config.OwnTasksStandby, "", shared, busy, false, string(hold.DevicesBusy), ""},
		{"a shared device's choice counts for nothing", "", config.OwnTasksStandby, shared, free, false, "r1", "r1"},
		{"other own solo overrides home", "", config.OwnTasksSolo, own, free, false, "r1", "r1"},
		{"home standby uses other own together", config.OwnTasksStandby, config.OwnTasksTogether, own, free, false, "r1", "r1"},
		{"other own standby uses home together", config.OwnTasksTogether, config.OwnTasksStandby, own, free, false, "m0", ""},
		{"both together prefer the workspace", config.OwnTasksTogether, config.OwnTasksTogether, own, free, false, "m0", "m0"},
		{"standby without another device waits", config.OwnTasksStandby, "", teammates, free, false, string(hold.DevicesStandby), ""},
		{"none shared: the workspace's own machine, not kept", "", "", teammates, free, false, "m0", ""},
		{"none shared, the workspace's busy: another of theirs", "", "", own, free, true, "r1", "r1"},
		{"a teammate's unshared device is never taken", "", "", teammates, free, true, string(hold.DevicesBusy), ""},
		{"all standby", config.OwnTasksStandby, config.OwnTasksStandby, own, free, false, string(hold.DevicesStandby), ""},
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

func TestStandbyHoldNamesOnlyADeviceThatCouldStart(t *testing.T) {
	for _, test := range []struct {
		name, other, wantOthers string
		standbyBusy             bool
	}{
		{"no other", "none", "none", false},
		{"other busy", "busy", "busy", false},
		{"other offline", "offline", "offline", false},
		{"standby busy", "none", "", true},
		{"standby and other busy", "busy", "", true},
		{"standby busy and other offline", "offline", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			p, here, hear := rig(t)
			p.Copies = copied{}
			storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
			storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'm0'")
			p.Reg.ShareOf = func(node string) (nodes.Share, error) {
				if node == "m0" {
					return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
				}
				if test.other == "none" {
					return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
				}
				return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil
			}
			working(t, p, "")
			if test.standbyBusy {
				working(t, p, "m0")
				here.CPU = 95
			}
			if test.other == "busy" {
				hear("r1", heard{cpu: 95})
				storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a8', 'RUNNING', 1, 'r1')")
			}
			if test.other == "offline" {
				unheard(p)
			}
			_, why := p.Where("bob")
			if test.wantOthers == "" {
				if why.Standby != nil {
					t.Fatalf("unavailable standby offered: %+v", why.Standby)
				}
				return
			}
			if why.Standby == nil || why.Standby.Device != "m0" || why.Standby.Others != test.wantOthers || why.Standby.Task != 1 {
				t.Fatalf("standby hold: %+v", why)
			}
			if test.other == "none" && why.Standby.Other != nil || test.other != "none" && (why.Standby.Other == nil || *why.Standby.Other != "r1") {
				t.Fatalf("other device: %+v", why.Standby)
			}
		})
	}
}

func TestStandbyDetailsDoNotOfferAnUnusableDevice(t *testing.T) {
	standby := []candidate{{node: "home", online: true}}
	for _, test := range []struct {
		name string
		list []candidate
		want string
	}{
		{"busy and offline", []candidate{{node: "one", online: true, full: true}, {node: "two", blocked: true}}, "busy"},
		{"missing tool", []candidate{{node: "one", online: true, blocked: true}}, ""},
		{"missing login", []candidate{{node: "one", online: true, loggedOut: true}}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := standbyHold(test.list, standby, 9)
			if test.want == "" {
				if got != nil {
					t.Fatalf("unexpected standby: %+v", got)
				}
			} else if got == nil || got.Others != test.want || got.Other != nil {
				t.Fatalf("standby: %+v", got)
			}
		})
	}
}

func TestExplicitDeviceStartsOnStandby(t *testing.T) {
	for _, picked := range []bool{false, true} {
		p, _, _ := rig(t)
		p.Reg.ShareOf = func(node string) (nodes.Share, error) {
			return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
		}
		storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks = 'standby' WHERE id = 'm0'")
		storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
		storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
		if picked {
			storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'm0' WHERE id = 1")
		} else {
			storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0' WHERE id = 1")
		}
		if node, why := p.Where("bob"); node != "" || !why.None() {
			t.Fatalf("picked=%v: device=%s hold=%+v", picked, node, why)
		}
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
