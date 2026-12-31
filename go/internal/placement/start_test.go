package placement

import (
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
)

// onlyOwn and oneShared are the devices startRig draws: r1 p1's own, or one shared with the team.
const onlyOwn, oneShared = false, true

// startRig is m0, the workspace's own, and r1, both p1's and not shared unless shared names r1, with the workspace copied to both.
func startRig(t *testing.T, shared bool) *Placer {
	t.Helper()
	p, _, _ := rig(t)
	p.Copies = copied{}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		if shared && node == "r1" {
			return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil
		}
		return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
	}
	return p
}

// An agent with no task starts where a person picked, else where its last conversation ran, else on a free shared device that holds its
// workspace, else on the workspace's own machine; a device closed to its person takes nothing.
func TestAnAgentWithNoTaskStartsInOrder(t *testing.T) {
	for _, at := range []struct {
		name, pick, last string
		shared           bool
		want             string
	}{
		{"nothing kept: the workspace's own", "", "", false, "m0"},
		{"a free shared device with a copy", "", "", true, "r1"},
		{"where its last conversation ran", "", "m0", true, "m0"},
		{"the pick before the last conversation", "r1", "m0", false, "r1"},
	} {
		t.Run(at.name, func(t *testing.T) {
			p := startRig(t, at.shared)
			storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = NULLIF(?, '') WHERE id = 1", at.pick)
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a1', 'IDLE', 1, NULLIF(?, ''))", at.last)
			if got := p.Machine("bob"); got != at.want {
				t.Fatalf("starts on %q, want %q", got, at.want)
			}
		})
	}
}

// A pick holds the agent on a device that is offline, saying why, and it starts there once back. A task it is given starts there too,
// unless a person set that task to Automatic.
func TestAPickHoldsAndCountsForTasks(t *testing.T) {
	p := startRig(t, onlyOwn)
	storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'r1' WHERE id = 1")
	heard := p.Reg.Own
	unheard(p)
	if why := p.Held("bob"); len(why) != 1 || why[0].Kind != hold.DeviceOffline || p.Machine("bob") != "r1" {
		t.Fatalf("an offline pick: %v on %s", why, p.Machine("bob"))
	}
	p.Reg.Own = heard
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	if got := p.Machine("bob"); got != "r1" {
		t.Fatalf("a task starts on %q, want the pick", got)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device_auto = 1 WHERE id = 1")
	if got := p.Machine("bob"); got != "m0" {
		t.Fatalf("a task set to Automatic starts on %q, want m0", got)
	}
}

// A pick places no task run for someone other than the agent's owner.
func TestAPickDoesNotPlaceAnothersTask(t *testing.T) {
	p := startRig(t, oneShared)
	storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'm0' WHERE id = 1")
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, run_as) VALUES(1, 'work', 'a1', 'p2', 1, 'p2')")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	if got := p.Machine("bob"); got != "r1" {
		t.Fatalf("p2's task starts on %q, want the shared device", got)
	}
}

// Automatic says where an agent would start with nothing kept, and nothing when no device is open to its person.
func TestAutomaticIgnoresThePick(t *testing.T) {
	p := startRig(t, oneShared)
	storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = 'm0' WHERE id = 1")
	if got, err := p.Automatic("a1", 0, "p1"); err != nil || got != "r1" {
		t.Fatalf("Automatic: %q %v", got, err)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil }
	p.idle = nil
	if got, err := p.Automatic("a1", 0, "p1"); err != nil || got != "" {
		t.Fatalf("with no device open: %q %v", got, err)
	}
}

// A conversation is elsewhere when the next session opens on a machine other than the one it ran on; this machine counts the same
// whether its id or nothing was recorded.
func TestAConversationIsElsewhereWhenTheNextSessionOpensOnAnotherMachine(t *testing.T) {
	for _, c := range []struct {
		name, pick, last string
		want             bool
	}{
		{"never recorded, starts here", "", "", false},
		{"ran here by id, starts here", "", "m0", false},
		{"ran on a runner, starts here", "m0", "r1", true},
		{"ran here, picked a runner", "r1", "m0", true},
		{"never recorded, picked a runner", "r1", "", true},
		{"ran on a runner, picked it", "r1", "r1", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := startRig(t, onlyOwn)
			storetest.Exec(t, p.DB, "UPDATE agents SET device_pick = NULLIF(?, '') WHERE id = 1", c.pick)
			storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a1', 'IDLE', 1, NULLIF(?, ''))", c.last)
			if got := p.ConversationElsewhere("bob"); got != c.want {
				t.Fatalf("elsewhere %v, want %v", got, c.want)
			}
		})
	}
}

// An agent whose session is open is where that session runs, whatever device its task kept.
func TestAnOpenSessionIsWhereItRunsNotWhereItsTaskWasPlaced(t *testing.T) {
	p := startRig(t, onlyOwn)
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'm0')")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task, node, terminal) VALUES('a1', 'IDLE', 1, 1, 'r1', '%1')")
	if got := p.Machine("bob"); got != "r1" {
		t.Fatalf("with its session open on r1: %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = NULL")
	if got := p.Machine("bob"); got != "m0" {
		t.Fatalf("with no session open it starts where its task is kept: %q", got)
	}
}

// New sessions of a vendor are held on a machine while its CLI is updated there, and go on once it is released; another vendor is not held.
func TestAVendorIsHeldOnAMachineWhileItsCLIIsUpdated(t *testing.T) {
	p := startRig(t, onlyOwn)
	node := p.Machine("bob")
	storetest.Exec(t, p.DB, "UPDATE agents SET vendor = 'codex' WHERE id = 1")
	if why := p.Held("bob"); len(why) != 0 {
		t.Fatalf("held before: %v", why)
	}
	release := p.HoldVendor(node, "claude", "its claude is being updated")
	if why := p.Held("bob"); len(why) != 0 {
		t.Fatalf("another vendor was held: %v", why)
	}
	release()
	release = p.HoldVendor(node, "codex", "its codex is being updated")
	if why := p.Held("bob"); len(why) != 1 || why[0].Kind != hold.DeviceUnfit {
		t.Fatalf("the vendor was not held: %v", why)
	}
	release()
	if why := p.Held("bob"); len(why) != 0 {
		t.Fatalf("still held after release: %v", why)
	}
}
