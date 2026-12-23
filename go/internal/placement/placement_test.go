package placement

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/loadgate"
	"github.com/handline/handline/go/scheduler/pause"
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
	why, _ := p.lacksBut(agent, n)
	return why
}

// heard is a runner's heartbeat: its CPU busy, its free memory of 16 GB and its sessions (each using agentCPU of the CPU and 1 GB).
type heard struct {
	cpu, agentCPU float64
	free          int64
	sessions      int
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
		"INSERT INTO nodes(id, joined_at, working, device) VALUES('m0', 1, 1, 'dev_m0'), ('r1', 2, 1, 'dev_r1')",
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
		b := runner.Beat{Version: "v1", Load: runner.Load{Cores: 4, CPU: new(h.cpu), AgentsCPU: new(h.agentCPU * float64(h.sessions)), RAMFree: h.free,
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
		return runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"claude"}}, Load: runner.Load{Cores: here.Cores, CPU: &here.CPU, AgentsCPU: &here.AgentsCPU,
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
		if node != "" || held != want || p.Held("bob") != held || pause.HoldsAll(held) != holdsAll {
			t.Fatalf("want %q: node %q, held %q, Held %q", want, node, held, p.Held("bob"))
		}
		if p.reserved["m0"] != 0 || p.reserved["r1"] != 0 || p.picked["bob"] != "" {
			t.Fatalf("a held start kept a slot: %v %v", p.reserved, p.picked)
		}
	}
	const nothingPasses, aPersonPasses = true, false
	waits := func(why string) { t.Helper(); check(pause.MachineHeld(why), nothingPasses) }
	busy := func(why string) { t.Helper(); check(loadgate.Busy(why), aPersonPasses) }
	limit(t, p, "m0", 50)
	here.CPU = 60
	working(t, p, "m0")
	busy("Mac mini is at its CPU limit")
	if why := p.CannotStart("bob"); why != "" {
		t.Fatalf("a load is no reason it cannot start: %q", why)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	waits("Mac mini is set to Off")
	if why := p.CannotStart("bob"); why != "Mac mini is set to Off" {
		t.Fatalf("CannotStart: %q", why)
	}

	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'r1'")
	waits("MacBook Air is set to Off")
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 1")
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
	if why := p.Held("bob"); why != "" {
		t.Fatalf("with a session up its work goes to it: %q", why)
	}
	hear("r1", heard{cpu: 10})
	if got := p.Next("bob"); got != "r1" || p.Held("bob") != "" {
		t.Fatalf("r1 under its limit again: %q", got)
	}
}

// An agent on no workspace's roster starts on the master, Off or not, as before machines were lent.
func TestAnAgentOnNoRosterStartsOnTheMaster(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	if node, held := p.Where("ghost"); node != "" || held != "" || p.Held("ghost") != "" || p.Next("ghost") != "" {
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
	if _, held := p.Where("ann"); held != loadgate.Busy("Mac mini is at its CPU limit") {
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
	if _, held := p.Where("bob"); held != pause.MachineHeld("MacBook Air: codex not installed") {
		t.Fatalf("no codex: %q", held)
	}
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(9, 1, 'bob-2', 'p1', 1, 'a1')")
	if _, held := p.Where("bob-2"); held != pause.MachineHeld("MacBook Air: codex not installed") {
		t.Fatalf("bob's temp runs bob's vendor: %q", held)
	}
}

func TestAHoldOnTheWorkspaceHoldsItsStartsAndTheWorkOfASessionItHas(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES('a1', 'IDLE', 1, 'hl:%1')")
	if p.Held("a1") != "" {
		t.Fatal("held before the hold")
	}
	p.Hold("w1", "shop is moving to MacBook Air")
	want := pause.MachineHeld("shop is moving to MacBook Air")
	if got := p.Held("a1"); got != want || !pause.HoldsAll(got) {
		t.Fatalf("held %q", got)
	}
	if node, held := p.Where("a1"); node != "" || held != want {
		t.Fatalf("where %q %q", node, held)
	}
	p.Unhold("w1")
	if p.Held("a1") != "" {
		t.Fatal("still held")
	}
	if _, held := p.Where("a1"); held != "" {
		t.Fatalf("start held %q", held)
	}
}

// A CPU limit holds a start only while an agent on that machine is mid-turn or a start picked it, and a person passes it.
func TestACPULimitHoldsOnlyWhileAnAgentWorksThereAndAPersonPassesIt(t *testing.T) {
	p, here, _ := rig(t)
	limit(t, p, "m0", 50)
	here.CPU = 90
	if node, held := p.Where("bob"); node != "" || held != "" {
		t.Fatalf("no agent works on the master, a program of the person's own does: %q %q", node, held)
	}
	p.Placed("bob", !opened)
	working(t, p, "r1")
	if held := p.Held("bob"); held != "" {
		t.Fatalf("an agent working on another machine held the master: %q", held)
	}
	working(t, p, "m0")
	if held := p.Held("bob"); !loadgate.IsBusy(held) {
		t.Fatalf("an agent works on the master: %q", held)
	}
	passes := false
	p.Passes = func(agent string) bool { return passes && agent == "bob" }
	if _, held := p.Where("bob"); held == "" {
		t.Fatal("started with no pass")
	}
	passes = true
	if node, held := p.Where("bob"); node != "" || held != "" {
		t.Fatalf("a person's pass: %q %q", node, held)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	if _, held := p.Where("bob"); held != pause.MachineHeld("Mac mini is set to Off") {
		t.Fatalf("a pass went past a machine set to Off: %q", held)
	}
}

// A runner none of an agent's accounts can start on holds its start, but is no machine that is off: HeldByMachine leaves the logins out,
// and still says it is Off.
func TestAMachineWithNoLoginOfTheAgentsIsNotHeldByTheMachine(t *testing.T) {
	p, _, _ := rig(t)
	storetest.Exec(t, p.DB, "UPDATE workspaces SET machine = 'r1'")
	p.Reg.StartsOn = func(string, string) (bool, team.AccountOff) { return false, team.AccountOff{} }
	if p.Held("bob") == "" || p.HeldByMachine("bob") != "" {
		t.Fatalf("no login there: Held %q, HeldByMachine %q", p.Held("bob"), p.HeldByMachine("bob"))
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'r1'")
	if got := p.HeldByMachine("bob"); got != pause.MachineHeld("MacBook Air is set to Off") {
		t.Fatalf("set to Off: %q", got)
	}
}
