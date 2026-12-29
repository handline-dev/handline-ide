package placement

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// sharing is rig with ben's task for bob, the master m0 shared with nobody and the runner r1 with the whole team; ben has no login on r1.
func sharing(t *testing.T) (*Placer, func(loggedIn bool)) {
	t.Helper()
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'") // the shop's checkout is on the runner
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'a1', 'p2', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	loggedIn := false
	p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) { return loggedIn, team.AccountOff{} }
	hear := func(in bool) {
		loggedIn = in
		b := runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"claude"}}, Load: runner.Load{Cores: 4, CPU: new(10.0), RAMFree: 8 * gb, RAMTotal: 16 * gb}}
		if in {
			b.Accounts = []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}
		}
		p.Reg.Hear("r1", b, time.Now())
	}
	hear(false)
	return p, hear
}

// A new task starts on a machine shared with its assigner, not on the workspace's; the machine is kept on the task once, and where no
// login of the assigner's is yet the agent waits there with the one reason that the login clears, read from the machine's report.
func TestATaskStartsOnASharedMachineAndWaitsThereForALogin(t *testing.T) {
	p, hear := sharing(t)
	node, why := p.Where("bob")
	if node != "" || why.Kind != hold.NotLoggedIn || why.Device != "r1" {
		t.Fatalf("the shop is on r1: bob goes to %q, held by %+v", node, why)
	}
	var device string
	if err := p.DB.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "r1" {
		t.Fatalf("the task keeps its machine: %q %v", device, err)
	}
	if held := p.Held("bob"); len(held) != 1 || held[0].Kind != hold.NotLoggedIn {
		t.Fatalf("held: %v", held)
	}
	hear(true) // a login there, with no event for the daemon to miss
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("after the login: %q %+v", node, why)
	}
}

func TestPickForUsesTheTakersSharedMachinesWithoutMakingASeat(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true, "r1": true}, copyable: true}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		if node == "r1" {
			return nodes.Share{Mode: config.SharePeople, Person: "p1", With: []string{"p2"}}, nil
		}
		return nodes.Share{Mode: config.SharePeople, Person: "p1"}, nil
	}
	key, err := paths.AgentKeyIn(p.DB, "bob")
	if err != nil {
		t.Fatal(err)
	}
	before, _, err := team.FindSeat(p.DB, key, "p2")
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.PickFor(key, "p2")
	if err != nil || got != "r1" {
		t.Fatalf("pick: %q %v", got, err)
	}
	_, seat, err := team.FindSeat(p.DB, key, "p2")
	if err != nil || seat != "" {
		t.Fatalf("created a seat of %q: %q %v", before, seat, err)
	}
}

func TestAssignedTaskWaitsWhenItsPersonLosesAccess(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil }
	if _, why := p.Where("bob"); why.Kind != hold.DeviceUnfit || why.Device != "r1" {
		t.Fatalf("an unshared machine must hold the task: %+v", why)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET run_as = 'p2'")
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("the machine's owner can use their private machine: %q %+v", node, why)
	}
}

// A task names the machine it was given from (This device) even when nobody shares it, and a machine that is not shared with its
// assigner is never picked for it.
func TestAThisDeviceTaskStaysOnItsMachineAndASharedOneIsOnlyForThoseItIsSharedWith(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0'")
	if got := p.Next("bob"); got != "" {
		t.Fatalf("a task given from the master starts there: %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = NULL")
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		return nodes.Share{Mode: config.SharePeople, With: []string{"p3"}, Person: "p1"}, nil
	}
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("no machine is shared with p2: the workspace's machine, %q", got)
	}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		return nodes.Share{Mode: config.SharePeople, With: []string{"p2"}, Person: "p1"}, nil
	}
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("a shared machine: %q", got)
	}
}

// An idle machine shared with the assigner that holds no copy of the workspace is never picked, and a This-device task given there waits
// with the one reason naming the workspace and the machine, read on every pass.
func TestAMachineWithoutTheWorkspaceIsNotPickedAndHoldsItsThisDeviceTask(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'") // the shop is on the master; r1 is shared and idle
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareTeam, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	if node, why := p.Where("bob"); node != "" || !why.None() {
		t.Fatalf("the shop is on m0, so r1 is not picked: %q %+v", node, why)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	for range 2 {
		node, why := p.Where("bob")
		if node != "" || why.Kind != hold.DeviceUnfit || why.Device != "r1" || why.Cause != "shop is not on MacBook Air" {
			t.Fatalf("a task on r1, where the shop is not: %q %+v", node, why)
		}
	}
	if held := p.Held("bob"); len(held) != 1 || held[0].Cause != "shop is not on MacBook Air" {
		t.Fatalf("held: %v", held)
	}
}

// fakeCopies is the machines that hold the workspace, and whether it can be copied to the others.
type fakeCopies struct {
	holds    map[string]bool
	copyable bool
}

func (f fakeCopies) Holds(_ int64, node string) bool { return f.holds[node] }
func (f fakeCopies) Copyable(int64) string {
	if f.copyable {
		return ""
	}
	return "shop has no remote to copy"
}
func (f fakeCopies) Wait(_ int64, node string) string {
	if f.holds[node] {
		return ""
	}
	return "copying shop to " + node
}

// Where copies can be made, a shared machine without the workspace may be picked, after those that hold it; a task on a machine that
// holds none waits there with the copy's reason, and one whose workspace cannot be copied never picks such a machine.
func TestAMachineThatCanBeCopiedToIsPickedAfterOnesThatHoldTheWorkspace(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareTeam, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true}, copyable: true}
	if got := p.Next("bob"); got != "" {
		t.Fatalf("m0 holds the shop and is picked: %q", got)
	}
	p.Copies = fakeCopies{holds: map[string]bool{"r1": true}, copyable: false}
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("only r1 holds it and it cannot be copied: %q", got)
	}
	p.Copies = fakeCopies{holds: map[string]bool{}, copyable: true}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	if _, why := p.Where("bob"); why.Kind != hold.DeviceUnfit || why.Cause != "copying shop to r1" {
		t.Fatalf("waiting for its copy: %+v", why)
	}
}

// A workspace that names no machine is on the main computer's, so a task placed on a runner waits there for its copy like any other.
func TestATaskOfAMainComputerWorkspaceWaitsOnARunnerForItsCopy(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = NULL")
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	if _, why := p.Where("bob"); why.Kind != hold.DeviceUnfit || why.Cause != "shop is not on MacBook Air" {
		t.Fatalf("with no copies at all: %+v", why)
	}
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true}, copyable: true}
	if _, why := p.Where("bob"); why.Kind != hold.DeviceUnfit || why.Cause != "copying shop to r1" {
		t.Fatalf("copying: %+v", why)
	}
}

// An assigned task waits on its machine even when the machine is set to Off.
func TestATaskKeptOnAMachineSetToOffWaitsThere(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareTeam, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'r1'")
	if node, why := p.Where("bob"); node != "" || why.Kind != hold.DeviceOff || why.Device != "r1" {
		t.Fatalf("the task must wait on r1: %q %+v", node, why)
	}
	var device string
	if err := p.DB.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "r1" {
		t.Fatalf("the task keeps its assigned machine: %q %v", device, err)
	}
}

func TestATaskKeptOnARemovedMachineWaitsThere(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1'")
	storetest.Exec(t, p.DB, "DELETE FROM nodes WHERE id = 'r1'")
	if n, err := p.needOf("bob"); err != nil || n.machine != "r1" {
		t.Fatalf("assigned task: %+v %v", n, err)
	}
	if _, why := p.Where("bob"); why.Kind != hold.DeviceUnfit || why.Cause != "Its machine was removed" {
		t.Fatalf("the removed machine must hold the task: %+v", why)
	}
	var device string
	if err := p.DB.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "r1" {
		t.Fatalf("the task lost its machine: %q %v", device, err)
	}
}

// A task kept on a machine whose Share no longer allows the person its agent runs for waits there with a device hold that says so (and
// so offers Move); the machine's own person and a person it names still start.
func TestAKeptTaskWaitsOnAMachineThatStoppedSharingWithItsPerson(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "INSERT INTO people(id, role, display_name, created_at) VALUES(1, 'owner', 'Ann', 1)")
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("shared with the team: %q %+v", node, why)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.SharePeople, Person: "p2"}, nil }
	node, why := p.Where("bob")
	if node != "" || why.Kind != hold.DeviceUnfit || why.Device != "r1" || why.Cause != "MacBook Air is not shared with Ann" {
		t.Fatalf("not shared: %q %+v", node, why)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) {
		return nodes.Share{Mode: config.SharePeople, With: []string{"p1"}, Person: "p2"}, nil
	}
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("named: %q %+v", node, why)
	}
}

// A task placed on a machine without its workspace keeps that machine as soon as its start is held for the copy: the copy is made for
// the machine a task keeps, and a start that waits is never asked where it opens.
func TestATaskKeepsItsPlacedMachineWhileItsStartWaitsForTheCopy(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true}, copyable: true}
	held := p.Held("bob")
	if len(held) != 1 || held[0].Cause != "copying shop to r1" {
		t.Fatalf("held for the copy: %v", held)
	}
	var device string
	if err := p.DB.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "r1" {
		t.Fatalf("the machine it waits on is kept: %q %v", device, err)
	}
}

// An idle session on the master moves to a shared machine its task is placed on; a task given to This device, or one placed where the
// session already runs, leaves it be.
func TestAnIdleSessionRelocatesOnlyWhereItsTaskMayStartElsewhere(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = 'pane1'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true, "r1": true}, copyable: true}
	if !p.Relocates("bob") {
		t.Fatal("the task is placed on r1 and the session is on the master")
	}
	if got := p.Next("bob"); got != "" {
		t.Fatalf("a session under way stays where it runs until it ends: %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET node = 'r1'")
	if p.Relocates("bob") {
		t.Fatal("the session already runs on r1")
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET node = NULL")
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0'")
	if p.Relocates("bob") {
		t.Fatal("This device was picked for the task")
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = NULL")
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = NULL")
	if p.Relocates("bob") {
		t.Fatal("a closed session has nothing to end")
	}
}

// The main computer's own machine holds a session for a person its Share does not allow, as a runner does.
func TestTheMainComputerHoldsASessionForAPersonItDoesNotShareWith(t *testing.T) {
	p, _ := sharing(t)
	storetest.Exec(t, p.DB, "INSERT INTO people(id, role, display_name, created_at) VALUES(1, 'owner', 'Ann', 1)")
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.SharePeople, Person: "p2"}, nil }
	if why := p.unshared(p.Reg.Self, need{agent: "a1"}); why.Kind != hold.DeviceUnfit || why.Device != p.Reg.Self {
		t.Fatalf("not shared: %+v", why)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil }
	if why := p.unshared(p.Reg.Self, need{agent: "a1"}); !why.None() {
		t.Fatalf("shared with the team: %+v", why)
	}
}
