package placement

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

const gb = int64(1) << 30

// opened is a terminal that opened where it was placed (Placed's ok).
const opened = true

// start is a session's start for agent whose terminal opens where it was placed.
func start(p *Placer, agent string) string {
	node, _ := p.Where(agent)
	p.Placed(agent, opened)
	return node
}

// lacks is why agent's machine cannot take its session now.
func lacks(t *testing.T, p *Placer, agent string) string {
	t.Helper()
	n, err := p.needOf(agent)
	if err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.lacksBut(agent, n).Clause()
}

// waitText and busyText are the words of a hold that waits for its machine and one that waits for the machine's load to calm down.
func waitText(why string) string {
	return "Waiting: " + why + ". It starts when its machine can take it."
}
func busyText(why string) string {
	return "Waiting: " + why + ". It starts by itself when it calms down."
}

// heard is a runner's heartbeat: its CPU busy, its free memory of 16 GB and its sessions (each using agentCPU of the CPU and 1 GB).
type heard struct {
	cpu, agentCPU float64
	free          int64
	sessions      int
	pressure      int
}

// rig is a master m0 ("Mac mini") and a runner r1 ("MacBook Air"), both On and linked, the workspace shop on the master and its agent
// a1 (bob). here is the master's own load.
func rig(t *testing.T) (*Placer, *Room, func(node string, h heard)) {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_m0', 'p1', 'Mac mini', 'h0', 1), ('dev_r1', 'p1', 'MacBook Air', 'h1', 1)",
		"INSERT INTO nodes(id, joined_at, device) VALUES('m0', 1, 'dev_m0'), ('r1', 2, 'dev_r1')",
		"INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/shop', 1, 'm0')",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1)",
	} {
		storetest.Exec(t, d, q)
	}
	reg := nodes.New(d, t.TempDir())
	reg.Self, reg.Version = "m0", "v1"
	now := time.Now()
	reg.SetClock(func() time.Time { return now })
	hear := func(node string, h heard) {
		if h.free == 0 {
			h.free = 8 * gb
		}
		b := runner.Beat{Version: "v1", Load: runner.Load{Pressure: h.pressure, Cores: 4, CPU: new(h.cpu), AgentsCPU: new(h.agentCPU * float64(h.sessions)), RAMFree: h.free,
			RAMTotal: 16 * gb, AgentsRSS: gb * int64(h.sessions)},
			Has: runner.Has{CLIs: []string{"claude"}}, Accounts: []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}}
		for i := 0; i < h.sessions; i++ {
			b.Sessions = append(b.Sessions, runner.BeatSession{Agent: "x", Handle: "%1"})
		}
		reg.Hear(node, b, now)
	}
	hear("r1", heard{cpu: 10})
	here := &Room{Cores: 4, CPU: 20, RAMFree: 8 * gb, RAMTotal: 16 * gb}
	reg.Own = func() runner.Beat {
		return runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"claude"}}, Load: runner.Load{Pressure: here.Pressure, Cores: here.Cores, CPU: &here.CPU, AgentsCPU: &here.AgentsCPU,
			AgentsRSS: here.AgentsRSS, RAMFree: here.RAMFree, RAMTotal: here.RAMTotal}}
	}
	p := &Placer{DB: d, Reg: reg}
	return p, here, hear
}

func limit(t *testing.T, p *Placer, node string, pct any) {
	t.Helper()
	if _, err := p.DB.Exec("UPDATE nodes SET cpu_limit_pct = ? WHERE id = ?", pct, node); err != nil {
		t.Fatal(err)
	}
}

// working puts another agent mid-turn on node, which a CPU limit needs before it holds anything; "" ends it.
func working(t *testing.T, p *Placer, node string) {
	t.Helper()
	storetest.Exec(t, p.DB, "DELETE FROM agent_state WHERE agent = 'a9'")
	if node != "" {
		storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, node) VALUES('a9', 'RUNNING', 1, ?)", node)
	}
}

// A session starts on its workspace's machine whatever the others' load, and that machine becomes the agent's once its terminal opens;
// a start there is no move, so its chat gets no line.
func TestASessionStartsOnlyOnItsWorkspacesMachine(t *testing.T) {
	p, here, hear := rig(t)
	here.CPU = 95
	if got := start(p, "bob"); got != "" {
		t.Fatalf("shop is on the master, busy as it is: bob went to %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	here.CPU = 0
	hear("r1", heard{cpu: 60})
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("shop is on r1, the master idle: Next %q", got)
	}
	if got := start(p, "bob"); got != "r1" {
		t.Fatalf("bob went to %q", got)
	}
	var node string
	if err := p.DB.QueryRow("SELECT node FROM agent_state WHERE agent = 'a1'").Scan(&node); err != nil || node != "r1" {
		t.Fatalf("its machine kept: %q %v", node, err)
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = NULL")
	if got := p.Next("bob"); got != "" {
		t.Fatalf("a workspace that names no machine is on the master: %q", got)
	}
}

// Its machine Off, offline or at its CPU limit, an agent's start waits and its status names that machine; nothing else takes it. With a
// session up its work goes to that session.
func TestItsMachineOffOfflineOrAtItsLimitHoldsTheStartWithTheMachineNamed(t *testing.T) {
	p, here, hear := rig(t)
	check := func(want string, holdsAll bool) {
		t.Helper()
		node, held := p.Where("bob")
		if node != "" || held.Text() != want || p.Held("bob").Text() != held.Text() || held.HoldsAll() != holdsAll {
			t.Fatalf("want %q: node %q, held %q, Held %q", want, node, held.Text(), p.Held("bob").Text())
		}
		if p.reserved["m0"] != 0 || p.reserved["r1"] != 0 || p.picked["bob"] != "" {
			t.Fatalf("a held start kept a slot: %v %v", p.reserved, p.picked)
		}
	}
	const nothingPasses, aPersonPasses = true, false
	waits := func(why string) { t.Helper(); check(waitText(why), nothingPasses) }
	busy := func(why string) { t.Helper(); check(busyText(why), aPersonPasses) }
	limit(t, p, "m0", 50)
	here.CPU = 60
	working(t, p, "m0")
	busy("Mac mini is at its CPU limit")
	if why := p.CannotStart("bob"); !why.None() {
		t.Fatalf("a load is no reason it cannot start: %q", why)
	}
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	at := p.Reg.Now()
	p.Reg.SetClock(func() time.Time { return at.Add(nodes.OfflineAfter + time.Second) })
	waits("MacBook Air is offline")
	p.Reg.SetClock(func() time.Time { return at })
	limit(t, p, "r1", 25)
	hear("r1", heard{cpu: 30})
	working(t, p, "r1")
	busy("MacBook Air is at its CPU limit")
	if why := lacks(t, p, "bob"); why != "MacBook Air is at its CPU limit" {
		t.Fatalf("r1's row: %q", why)
	}

	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'r1:%1')")
	if why := p.Held("bob"); len(why) > 0 {
		t.Fatalf("with a session up its work goes to it: %q", why)
	}
	hear("r1", heard{cpu: 10})
	if got := p.Next("bob"); got != "r1" || len(p.Held("bob")) > 0 {
		t.Fatalf("r1 under its limit again: %q", got)
	}
}

// An agent on no workspace's roster starts on the master, as before machines were lent.
func TestAnAgentOnNoRosterStartsOnTheMaster(t *testing.T) {
	p, _, _ := rig(t)
	if node, held := p.Where("ghost"); node != "" || !held.None() || len(p.Held("ghost")) > 0 || p.Next("ghost") != "" {
		t.Fatalf("ghost: %q %q", node, held)
	}
}

// A pick holds its slot until its terminal opens: two starts at once never take a runner's last one. One whose terminal did not open
// gives it back and does not become the agent's machine.
func TestAPickHoldsItsSlotAndIsKeptOnlyOnceItsTerminalOpens(t *testing.T) {
	p, _, hear := rig(t)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	if got, _ := p.Where("bob"); got != "r1" {
		t.Fatalf("bob went to %q", got)
	}
	p.Placed("bob", !opened)
	var node sql.NullString
	p.DB.QueryRow("SELECT node FROM agent_state WHERE agent = 'a1'").Scan(&node)
	if node.Valid {
		t.Fatalf("a terminal that did not open made %q bob's machine", node.String)
	}
	storetest.Exec(t, p.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('x', 'r1', '%1', 1)")
	hear("r1", heard{cpu: 10, sessions: 1})
	if got, _ := p.Where("bob"); got != "r1" || p.reserved["r1"] != 1 {
		t.Fatalf("bob went to %q, held %v", got, p.reserved)
	}
}

// Sessions picked for a machine and not open yet count as using what its open sessions use on average, and on a machine with none open
// as one core busy.
func TestAPickCountsAsAnAverageSessionOrOneCore(t *testing.T) {
	p, here, hear := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	limit(t, p, "m0", 50)
	here.CPU = 30
	if got, _ := p.Where("bob"); got != "" { // then 30% and bob's core of four: 55%
		t.Fatalf("bob went to %q", got)
	}
	if _, held := p.Where("ann"); held.Text() != busyText("Mac mini is at its CPU limit") {
		t.Fatalf("ann with bob's pick on an idle master: %q", held)
	}
	p.Placed("bob", !opened)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	limit(t, p, "r1", 50)
	storetest.Exec(t, p.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('x', 'r1', '%1', 1)")
	hear("r1", heard{cpu: 30, agentCPU: 15, sessions: 1})
	if got, _ := p.Where("bob"); got != "r1" {
		t.Fatalf("bob went to %q", got)
	}
	if why := lacks(t, p, "ann"); why != "" {
		t.Fatalf("r1 at 45%% with bob's pick: %q", why)
	}
	if got, _ := p.Where("ann"); got != "r1" {
		t.Fatalf("ann went to %q", got)
	}
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(3, 1, 'cat', 'p1', 1)")
	if why := lacks(t, p, "cat"); why != "MacBook Air is at its CPU limit" {
		t.Fatalf("r1 at 60%% with both picks: %q", why)
	}
}

// A runner where none of the agent's accounts is logged in, or without its vendor's CLI, cannot take its
// session: it waits, the runner named.
func TestARunnerWithoutTheAgentsAccountOrCLIHoldsItsStart(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	p.Reg.StartsOn = func(agent, n string) (bool, team.AccountOff) { return false, team.AccountOff{} }
	if why := lacks(t, p, "bob"); why != "MacBook Air: none of its accounts can start there" {
		t.Fatalf("no account: %q", why)
	}
	p.Reg.StartsOn = nil
	storetest.Exec(t, p.DB, "UPDATE agents SET vendor = 'codex'")
	if _, held := p.Where("bob"); held.Text() != waitText("MacBook Air: codex not installed") {
		t.Fatalf("no codex: %q", held)
	}
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(9, 1, 'bob-2', 'p1', 1, 'a1')")
	if _, held := p.Where("bob-2"); held.Text() != waitText("MacBook Air: codex not installed") {
		t.Fatalf("bob's temp runs bob's vendor: %q", held)
	}
}

func TestAHoldOnTheWorkspaceHoldsItsStartsAndTheWorkOfASessionItHas(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'hl:%1')")
	if len(p.Held("a1")) > 0 {
		t.Fatal("held before the hold")
	}
	p.Hold("w1", "shop is moving to MacBook Air")
	want := waitText("shop is moving to MacBook Air")
	if got := p.Held("a1"); got.Text() != want || !got.HoldsAll() {
		t.Fatalf("held %q", got.Text())
	}
	if node, held := p.Where("a1"); node != "" || held.Text() != want {
		t.Fatalf("where %q %q", node, held)
	}
	p.Unhold("w1")
	if len(p.Held("a1")) > 0 {
		t.Fatal("still held")
	}
	if _, held := p.Where("a1"); !held.None() {
		t.Fatalf("start held %q", held)
	}
}

func TestAnAgentHoldKeepsItsStartsAndTurnsButNotItsTeammates(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'hl:%1')")
	p.Hold("a1", "task is moving")
	if got := p.Held("a1"); !got.HoldsAll() {
		t.Fatalf("the session can still receive turns: %v", got)
	}
	if _, why := p.Where("a1"); why.None() {
		t.Fatal("the held agent can still start")
	}
	if _, why := p.Where("a2"); !why.None() {
		t.Fatalf("the teammate was held: %v", why)
	}
	if !p.Picking("a2") {
		t.Fatal("the teammate start was not recorded")
	}
	const placementSucceeded = false
	p.Placed("a2", placementSucceeded)
	if p.Picking("a2") {
		t.Fatal("the finished pick remains")
	}
	p.Unhold("a1")
	if got := p.Held("a1"); len(got) != 0 {
		t.Fatalf("the agent is still held: %v", got)
	}
}

func TestTaskAndWorkspaceMovesCannotHoldTheSameAgent(t *testing.T) {
	p, _, _ := rig(t)
	if !p.HoldAgent("a1", "task is moving") {
		t.Fatal("task move was not held")
	}
	if p.HoldWorkspace("w1", "workspace is moving") {
		t.Fatal("workspace moved while its agent was moving")
	}
	p.Unhold("a1")
	if !p.HoldWorkspace("w1", "workspace is moving") {
		t.Fatal("workspace move was not held")
	}
	if p.HoldAgent("a1", "task is moving") {
		t.Fatal("task moved while its workspace was moving")
	}
}

// A CPU limit holds a start only while an agent on that machine is mid-turn or a start picked it, and a person passes it.
func TestACPULimitHoldsOnlyWhileAnAgentWorksThereAndAPersonPassesIt(t *testing.T) {
	p, here, _ := rig(t)
	limit(t, p, "m0", 50)
	here.CPU = 90
	if node, held := p.Where("bob"); node != "" || !held.None() {
		t.Fatalf("no agent works on the master, a program of the person's own does: %q %q", node, held)
	}
	p.Placed("bob", !opened)
	working(t, p, "r1")
	if held := p.Held("bob"); len(held) > 0 {
		t.Fatalf("an agent working on another machine held the master: %q", held.Text())
	}
	working(t, p, "m0")
	if held := p.Held("bob"); !held.First().IsBusy() {
		t.Fatalf("an agent works on the master: %q", held.Text())
	}
	passes := false
	p.Passes = func(agent string) bool { return passes && agent == "bob" }
	if _, held := p.Where("bob"); held.None() {
		t.Fatal("started with no pass")
	}
	passes = true
	if node, held := p.Where("bob"); node != "" || !held.None() {
		t.Fatalf("a person's pass: %q %q", node, held)
	}
}

// A machine its person set no limit for is busy at 90 %, and a limit they kept stays.
func TestAMachineWithNoLimitSetIsBusyAtNinety(t *testing.T) {
	p, here, _ := rig(t)
	working(t, p, "m0")
	for _, at := range []struct {
		limit any
		cpu   float64
		busy  bool
	}{{nil, 89, false}, {nil, 90, true}, {75, 74, false}, {75, 75, true}} {
		limit(t, p, "m0", at.limit)
		here.CPU = at.cpu
		if held := p.Held("bob"); held.First().IsBusy() != at.busy {
			t.Errorf("limit %v at %v%% CPU: held %q, want busy %v", at.limit, at.cpu, held.Text(), at.busy)
		}
	}
}

// A machine under memory pressure is busy as one at its CPU limit is, at warning and at critical: the same wait, which a person passes.
// A normal level frees the start, and a runner that sends no level holds nothing.
func TestAMachineUnderMemoryPressureIsBusy(t *testing.T) {
	p, here, hear := rig(t)
	working(t, p, "m0")
	for level, busy := range map[int]bool{0: false, 1: false, 2: true, 4: true} {
		here.Pressure = level
		if held := p.Held("bob"); held.First().IsBusy() != busy {
			t.Errorf("level %d: held %q, want busy %v", level, held.Text(), busy)
		}
	}
	here.Pressure = 2
	if _, held := p.Where("bob"); held.Text() != busyText("Mac mini is under memory pressure") || held.HoldsAll() {
		t.Fatalf("held %q", held.Text())
	}
	p.Passes = func(agent string) bool { return agent == "bob" }
	if _, held := p.Where("bob"); !held.None() {
		t.Fatalf("a person's pass: %q", held.Text())
	}
	p.Placed("bob", !opened)
	p.Passes = nil
	here.Pressure = 1
	if _, held := p.Where("bob"); !held.None() {
		t.Fatalf("back to normal: %q", held.Text())
	}
	p.Placed("bob", !opened)

	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	working(t, p, "r1")
	hear("r1", heard{cpu: 10, pressure: 2})
	if why := lacks(t, p, "bob"); why != "MacBook Air is under memory pressure" {
		t.Fatalf("a runner's level: %q", why)
	}
	hear("r1", heard{cpu: 10})
	if held := p.Held("bob"); len(held) > 0 {
		t.Fatalf("a runner that sends no level: %q", held.Text())
	}
}

// A runner none of an agent's accounts can start on holds its start, but is no machine that cannot take it: HeldByMachine leaves the logins out.
func TestAMachineWithNoLoginOfTheAgentsIsNotHeldByTheMachine(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) { return false, team.AccountOff{} }
	if len(p.Held("bob")) == 0 || len(p.HeldByMachine("bob")) > 0 {
		t.Fatalf("no login there: Held %q, HeldByMachine %q", p.Held("bob").Text(), p.HeldByMachine("bob").Text())
	}
}

// restarted is a placer on the same board as p with a registry that has heard nothing: a daemon that has just started. hear gives it the
// runner r1's heartbeat again, with the CLIs it has.
func restarted(t *testing.T, p *Placer) (*Placer, func(clis ...string)) {
	t.Helper()
	reg := nodes.New(p.DB, t.TempDir())
	reg.Self, reg.Version = "m0", "v1"
	now := time.Now()
	reg.SetClock(func() time.Time { return now })
	reg.Own = p.Reg.Own
	reg.StartsOn = p.Reg.StartsOn
	return &Placer{DB: p.DB, Reg: reg}, func(clis ...string) {
		reg.Hear("r1", runner.Beat{Version: "v1", Load: runner.Load{Cores: 4, CPU: new(10.0), RAMFree: 8 * gb, RAMTotal: 16 * gb},
			Has: runner.Has{CLIs: clis}, Accounts: []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}}, now)
	}
}

// Each reason that holds an agent's start is read again from state at each ask: it holds while its condition does, it is gone with the
// condition, and a daemon that starts in between reads the same.
func TestEachReasonHoldsClearsAndIsReadAgainByADaemonThatJustStarted(t *testing.T) {
	kind := func(p *Placer) hold.Kind { return p.Held("bob").First().Kind }
	t.Run("a device that is offline", func(t *testing.T) {
		p, _, _ := rig(t)
		storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
		again, hear := restarted(t, p)
		if kind(again) != hold.DeviceOffline {
			t.Fatalf("a runner not heard since the start is not offline: %v", again.Held("bob"))
		}
		hear("claude")
		if len(again.Held("bob")) != 0 {
			t.Fatalf("held once it is heard: %v", again.Held("bob"))
		}
	})
	t.Run("a tool not installed on the device", func(t *testing.T) {
		p, _, _ := rig(t)
		storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
		storetest.Exec(t, p.DB, "UPDATE agents SET vendor = 'codex'")
		again, hear := restarted(t, p)
		hear("claude")
		if kind(again) != hold.ToolMissing {
			t.Fatalf("not held for the missing tool: %v", again.Held("bob"))
		}
		hear("claude", "codex")
		if len(again.Held("bob")) != 0 {
			t.Fatalf("held once it is installed: %v", again.Held("bob"))
		}
	})
	t.Run("no login on the device", func(t *testing.T) {
		p, _, _ := rig(t)
		storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
		loggedIn := false
		p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) { return loggedIn, team.AccountOff{} }
		again, hear := restarted(t, p)
		hear("claude")
		if kind(again) != hold.NoAccount && kind(again) != hold.NotLoggedIn {
			t.Fatalf("not held for the login: %v", again.Held("bob"))
		}
		if len(again.HeldByMachine("bob")) != 0 {
			t.Fatalf("a login is no reason its device cannot take it: %v", again.HeldByMachine("bob"))
		}
		loggedIn = true
		if len(again.Held("bob")) != 0 {
			t.Fatalf("held once logged in: %v", again.Held("bob"))
		}
	})
	t.Run("a workspace that is moving", func(t *testing.T) {
		p, _, _ := rig(t)
		p.Hold("w1", "shop is moving to MacBook Air")
		if kind(p) != hold.WorkspaceMoving {
			t.Fatalf("not held: %v", p.Held("bob"))
		}
		p.Unhold("w1")
		if len(p.Held("bob")) != 0 {
			t.Fatalf("held after the move: %v", p.Held("bob"))
		}
	})
}

// What Where would open nowhere, Refuses says before a wake writes anything, and it holds no slot: an offline machine, and a folder
// that is gone from this one.
func TestRefusesIsWheresRuleWithoutAPick(t *testing.T) {
	p, _, _ := rig(t)
	if why := p.Refuses("bob"); !why.None() || len(p.picked) != 0 {
		t.Fatalf("%v %v", why, p.picked)
	}
	gone := "/shop"
	p.FolderGone = func(string) string { return gone }
	if why := p.Refuses("bob").Text(); why != waitText("/shop is not on Mac mini") {
		t.Fatalf("%q", why)
	}
	if _, why := p.Where("bob"); why.Text() != p.Refuses("bob").Text() {
		t.Fatalf("Where: %q", why.Text())
	}
	gone = ""
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r2'")
	if why := p.Refuses("bob"); why.None() || len(p.picked) != 0 {
		t.Fatalf("a machine that cannot take it: %v %v", why, p.picked)
	}
}
