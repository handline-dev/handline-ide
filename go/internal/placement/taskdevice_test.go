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

func privateMachines(node string) (nodes.Share, error) {
	if node == "r1" {
		return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil
	}
	return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
}

// A new task starts on a machine shared with its assigner, not on the workspace's. While no login of the assigner's is there yet the
// agent waits with the reason that the login clears, read from the machine's report, and the task keeps no machine; once it starts, the
// machine is kept on the task.
func TestATaskStartsOnASharedMachineAndWaitsThereForALogin(t *testing.T) {
	p, hear := sharing(t)
	node, why := p.Where("bob")
	if node != "" || why.Kind != hold.NotLoggedIn || why.Device != "r1" {
		t.Fatalf("the shop is on r1: bob goes to %q, held by %+v", node, why)
	}
	var device string
	if err := p.DB.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "" {
		t.Fatalf("a task that waits keeps no machine: %q %v", device, err)
	}
	if held := p.Held("bob"); len(held) != 1 || held[0].Kind != hold.NotLoggedIn {
		t.Fatalf("held: %v", held)
	}
	hear(true) // a login there, with no event for the daemon to miss
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("after the login: %q %+v", node, why)
	}
	if err := p.DB.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "r1" {
		t.Fatalf("the task keeps its machine: %q %v", device, err)
	}
}

func TestPickForUsesTheTakersSharedMachinesWithoutMakingASeat(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true, "r1": true}, copyable: true}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		if node == "r1" {
			return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
		}
		return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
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

func TestPickForWaitingPassesCPUButKeepsHardAvailability(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	limit(t, p, "r1", 25)
	p.reserved = map[string]int{"r1": 1}
	working(t, p, "r1")
	if node, err := p.PickFor("bob", "p2"); err != nil || node != "" {
		t.Fatalf("automatic pick: %q %v", node, err)
	}
	if node, err := p.PickForMove("bob", "p2"); err != nil || node != "r1" {
		t.Fatalf("running move: %q %v", node, err)
	}
	node, err := p.PickForWaiting("bob", "p2", func(node string) bool { return node == "r1" })
	if err != nil || node != "r1" {
		t.Fatalf("person's pick: %q %v", node, err)
	}
	node, err = p.PickForWaiting("bob", "p2", func(string) bool { return false })
	if err != nil || node != "" {
		t.Fatalf("unavailable pick: %q %v", node, err)
	}
}

func TestRoomForWaitingTaskUsesItsMachineInsteadOfTheCurrentTask(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0' WHERE id = 1")
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(2, 'waiting', 'a1', 'p2', 1, 'r1')")
	limit(t, p, "m0", 25)
	p.reserved = map[string]int{"m0": 1}
	working(t, p, "m0")
	node, why, _, err := p.RoomForTask("bob", 2)
	if err != nil || node != "r1" || why != "" {
		t.Fatalf("waiting task room: %q %q %v", node, why, err)
	}
	node, why, _, err = p.RoomForNewTask("bob", "r1")
	if err != nil || node != "r1" || why != "" {
		t.Fatalf("new task room: %q %q %v", node, why, err)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0' WHERE id = 2")
	node, why, _, err = p.RoomForTask("bob", 2)
	if err != nil || node != "m0" || why == "" {
		t.Fatalf("busy machine room: %q %q %v", node, why, err)
	}
	_, _, busy, err := p.RoomForTask("bob", 2)
	if err != nil || busy.Kind != hold.CPULimit || busy.Device != "m0" || !CountsAsFull(busy) {
		t.Fatalf("busy machine: %+v %v", busy, err)
	}
}

func TestWorkspaceMoveRequiresAReachableCopy(t *testing.T) {
	p, _ := sharing(t)
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true}, copyable: false}
	if why, err := p.WorkspaceMoveWhy("bob", "r1"); err != nil || why != "shop has no remote to copy" {
		t.Fatalf("uncopyable workspace: %q %v", why, err)
	}
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true}, copyable: true}
	if why, err := p.WorkspaceMoveWhy("bob", "r1"); err != nil || why != "" {
		t.Fatalf("copyable workspace: %q %v", why, err)
	}
}

func TestRoomForWaitingTaskUsesThePersonItRunsFor(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	p.Copies = copied{}
	storetest.Exec(t, p.DB, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'waiting', 'a1', 'p2', 1)")
	p.Reg.ShareOf = privateMachines
	if node, why, _, err := p.RoomForTask("bob", 2); err != nil || why != "" || node != "m0" {
		t.Fatalf("agent owner's device, not opener's: %q %q %v", node, why, err)
	}
	if node, why, _, err := p.RoomForNewTask("bob", ""); err != nil || why != "" || node != "m0" {
		t.Fatalf("new work uses agent owner's device: %q %q %v", node, why, err)
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET run_as='p2' WHERE id=2")
	if node, why, _, err := p.RoomForTask("bob", 2); err != nil || why != "" || node != "r1" {
		t.Fatalf("run-as person's device: %q %q %v", node, why, err)
	}
}

func TestHelperRoomCountsTheOriginalAgentsReservation(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	p.Copies = copied{}
	storetest.Exec(t, p.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'waiting', 'a1', 'p1', 1)")
	storetest.Exec(t, p.DB, "UPDATE nodes SET own_tasks='together', cpu_limit_pct=25 WHERE id='m0'")
	p.reserved = map[string]int{"m0": 1}
	p.picked = map[string]string{"a1": "m0"}
	if node, why, _, err := p.RoomForTask("bob", 2); err != nil || why != "" || node != "r1" {
		t.Fatalf("the helper should use the free shared device: %q %q %v", node, why, err)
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
		return nodes.Share{Mode: config.ShareOff, Person: "p1"}, nil
	}
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("no machine is shared with p2: the workspace's machine, %q", got)
	}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) {
		return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil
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
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil }
	node, why := p.Where("bob")
	if node != "" || why.Kind != hold.DeviceUnfit || why.Device != "r1" || why.Cause != "MacBook Air is not shared with Ann" {
		t.Fatalf("not shared: %q %+v", node, why)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) {
		return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil
	}
	if node, why := p.Where("bob"); node != "r1" || !why.None() {
		t.Fatalf("shared again: %q %+v", node, why)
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

func TestACommittedTaskReturnsToItsKeptDevice(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = 'pane1', node = 'r1'")
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0' WHERE id = 1")
	storetest.Exec(t, p.DB, "INSERT INTO task_refs(task, claim, ref, sha) VALUES(1, 0, 'ref', 'commit')")
	if !p.Relocates("bob") {
		t.Fatal("the task's commit is on the other device")
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET node = 'm0'")
	if p.Relocates("bob") {
		t.Fatal("the session is already on the task's device")
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = NULL WHERE id = 1")
	if p.Relocates("bob") {
		t.Fatal("a commit without a kept device does not identify its location")
	}
	storetest.Exec(t, p.DB, "UPDATE task_refs SET sha = '', reported_sha = 'commit' WHERE task = 1")
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'r1' WHERE id = 1")
	if !p.Relocates("bob") {
		t.Fatal("reported work on another device requires relocation")
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = 'm0' WHERE id = 1")
	if p.Relocates("bob") {
		t.Fatal("reported work on the session device stays")
	}
	storetest.Exec(t, p.DB, "UPDATE tasks SET device = NULL WHERE id = 1")
	if p.Relocates("bob") {
		t.Fatal("reported work without a kept device stays")
	}
}

func TestAnUncommittedResumedTaskStaysWithItsSession(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = 'pane1'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true, "r1": true}, copyable: true}
	storetest.Exec(t, p.DB, "INSERT INTO events(agent, kind, ts, payload) VALUES('a1', 'task_begin', 1, '{\"task_id\":1}')")
	if p.Relocates("bob") {
		t.Fatal("a resumed task without a recorded commit stays in the session")
	}
}

// The move closes the session before it commits: a pick kept in between would make it refuse the task as moved already.
func TestATaskBeingMovedKeepsNoPickedMachine(t *testing.T) {
	p, hear := sharing(t)
	hear(true)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'm0'")
	shares := map[string]nodes.Share{"m0": {Mode: config.ShareOff, Person: "p1"}, "r1": {Mode: config.ShareTeam, Person: "p1"}}
	p.Reg.ShareOf = func(node string) (nodes.Share, error) { return shares[node], nil }
	p.Copies = fakeCopies{holds: map[string]bool{"m0": true, "r1": true}, copyable: true}
	key, err := paths.AgentKeyIn(p.DB, "bob")
	if err != nil {
		t.Fatal(err)
	}
	if !p.HoldAgent(key, "T1 is moving") {
		t.Fatal("the move did not hold the agent")
	}
	device := func() (device string) {
		t.Helper()
		if err := p.DB.QueryRow("SELECT COALESCE(device, '') FROM tasks WHERE id = 1").Scan(&device); err != nil {
			t.Fatal(err)
		}
		return device
	}
	p.Held("bob")
	p.Refuses("bob")
	p.Where("bob")
	if got := device(); got != "" {
		t.Fatalf("kept during the move: %q", got)
	}
	p.Unhold(key)
	p.Held("bob")
	if got := device(); got != "r1" {
		t.Fatalf("kept after the move let go: %q", got)
	}
}

// The main computer's own machine holds a session for a person its Share does not allow, as a runner does.
func TestTheMainComputerHoldsASessionForAPersonItDoesNotShareWith(t *testing.T) {
	p, _ := sharing(t)
	storetest.Exec(t, p.DB, "INSERT INTO people(id, role, display_name, created_at) VALUES(1, 'owner', 'Ann', 1)")
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareOff, Person: "p2"}, nil }
	if why := p.unshared(p.Reg.Self, need{agent: "a1"}); why.Kind != hold.DeviceUnfit || why.Device != p.Reg.Self {
		t.Fatalf("not shared: %+v", why)
	}
	p.Reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p2"}, nil }
	if why := p.unshared(p.Reg.Self, need{agent: "a1"}); !why.None() {
		t.Fatalf("shared with the team: %+v", why)
	}
}
