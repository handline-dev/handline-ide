package placement

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/pause"
)

const gb = int64(1) << 30

// heavy gives the agent keyed key heavy command time of hours over its last week, as shape.
func heavy(t *testing.T, p *Placer, key, shape string, hours int64) {
	t.Helper()
	if _, err := p.DB.Exec("INSERT INTO heavy_runs(agent, ended, seconds, shape) VALUES(?, ?, ?, ?)", key, p.now()-3600, hours*3600, shape); err != nil {
		t.Fatal(err)
	}
}

// start is a session's start for agent whose terminal opens where it was placed.
func start(p *Placer, agent string) string {
	node, _ := p.Where(agent)
	p.Placed(agent, true)
	return node
}

// heard is a runner's heartbeat: its CPU busy, its free memory of 16 GB, its sessions (each using agentCPU of the CPU and 1 GB) and the
// programs it has.
type heard struct {
	cpu, agentCPU float64
	free          int64
	sessions      int
	programs      []string
}

// two is a master m0 ("mac") with two runners On, r1 ("one") and r2 ("two"), both holding the shop workspace, and the agent a1 (bob) of
// shop. here is the master's own load.
func two(t *testing.T) (*Placer, *Room, func(node string, h heard)) {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range []string{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/shop', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1)",
		"INSERT INTO nodes(id, name, joined_at, working) VALUES('m0', 'mac', 1, 1), ('r1', 'one', 2, 1), ('r2', 'two', 3, 1)",
	} {
		if _, err := d.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	reg := nodes.New(d, t.TempDir())
	reg.Self, reg.Version = "m0", "v1"
	now := time.Now()
	reg.SetClock(func() time.Time { return now })
	hear := func(node string, h heard) {
		if h.free == 0 {
			h.free = 8 * gb
		}
		b := runner.Beat{Version: "v1", Load: runner.Load{Cores: 4, CPU: h.cpu, AgentsCPU: h.agentCPU * float64(h.sessions), RAMFree: h.free,
			RAMTotal: 16 * gb, AgentsRSS: gb * int64(h.sessions)},
			Has: runner.Has{CLIs: []string{"claude"}, Programs: h.programs}, Accounts: []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}}
		for i := 0; i < h.sessions; i++ {
			b.Sessions = append(b.Sessions, runner.BeatSession{Agent: "x", Handle: "%1"})
		}
		reg.Hear(node, b, now)
	}
	hear("r1", heard{cpu: 30})
	hear("r2", heard{cpu: 10})
	here := &Room{CPU: 20, RAMFree: 8 * gb, RAMTotal: 16 * gb}
	p := &Placer{DB: d, Reg: reg, Home: t.TempDir(),
		Holds:  func(node, ws string) bool { return ws == "w1" },
		Here:   func() (Room, error) { return *here, nil },
		Limits: func() Limits { return Limits{Sessions: 4} }}
	return p, here, hear
}

func limit(t *testing.T, p *Placer, node string, pct any) {
	t.Helper()
	if _, err := p.DB.Exec("UPDATE nodes SET cpu_limit_pct = ? WHERE id = ?", pct, node); err != nil {
		t.Fatal(err)
	}
}

// The master takes every start while it is under its CPU limit, an agent with heavy commands too; over it a start goes to the device with
// the most CPU under its limit, says why in the agent's chat, and stays there while that device has room.
func TestTheMasterTakesStartsUntilItsLimitThenTheyGoWhereThereIsRoom(t *testing.T) {
	p, here, hear := two(t)
	heavy(t, p, "a1", "check.sh", 30)
	if got := start(p, "bob"); got != "" {
		t.Fatalf("with no limit set an agent with heavy commands went to %q", got)
	}
	here.CPU = 92
	if got := start(p, "bob"); got != "" {
		t.Fatalf("no limit on the master: at 92%% it went to %q", got)
	}
	limit(t, p, "m0", 50)
	if st, _ := p.Status("bob"); st.Device != "r2" || st.Why != "mac CPU at 92%" {
		t.Fatalf("over its 50%% the master: %+v", st)
	}
	if got := start(p, "bob"); got != "r2" {
		t.Fatalf("over its limit the master sent it to %q, not r2 with the most CPU free", got)
	}
	var reason string
	err := p.DB.QueryRow("SELECT json_extract(payload, '$.reason') FROM events WHERE agent = 'a1' AND kind = 'machine_moved'").Scan(&reason)
	if err != nil || reason != "mac CPU at 92%" {
		t.Fatalf("the chat's reason: %q %v", reason, err)
	}
	here.CPU = 10
	hear("r1", heard{cpu: 0})
	if got := start(p, "bob"); got != "r2" {
		t.Fatalf("its last device has room: it went to %q", got)
	}
	var moves int
	if err := p.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent = 'a1' AND kind = 'machine_moved'").Scan(&moves); err != nil || moves != 1 {
		t.Fatalf("a start on its last device said a move: %d", moves)
	}
}

// A runner's CPU limit is a hard line and the memory floor holds on every device; one that has the programs the agent's heavy commands
// ran comes before one with more CPU free; with no device under its limits a start stays on the master.
func TestARunnersLimitIsAHardLineAndItsProgramsComeFirst(t *testing.T) {
	p, here, hear := two(t)
	limit(t, p, "m0", 25)
	here.CPU = 60
	heavy(t, p, "a1", "xcodebuild test", 1)
	hear("r1", heard{cpu: 40, programs: []string{"xcodebuild"}})
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("it went to %q, not r1 with xcodebuild", got)
	}
	limit(t, p, "r1", 25)
	if why := p.Lacks("bob", "r1"); why != "CPU at 40%" {
		t.Fatalf("r1 over its 25%%: %q", why)
	}
	if got := p.Next("bob"); got != "r2" {
		t.Fatalf("with r1 over its limit it went to %q", got)
	}
	p.Limits = func() Limits { return Limits{Sessions: 4, RAMFreePct: 20} }
	hear("r2", heard{cpu: 10, free: 2 * gb})
	if why := p.Lacks("bob", "r2"); why != "memory at 12% free" {
		t.Fatalf("r2 under the floor: %q", why)
	}
	st, _ := p.Status("bob")
	if st.Device != "m0" || st.Why != "mac CPU at 60%; one: CPU at 40%, so it stays here" {
		t.Fatalf("no device with room: %+v", st)
	}
}

// Sessions picked for a machine and not open yet count as using what its open sessions use on average.
func TestAPickCountsAsAnAverageSession(t *testing.T) {
	p, here, hear := two(t)
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	limit(t, p, "m0", 50)
	limit(t, p, "r1", 75)
	limit(t, p, "r2", 50)
	here.CPU = 80
	hear("r1", heard{cpu: 70})
	hear("r2", heard{cpu: 40, agentCPU: 15, sessions: 1})
	storetest.Exec(t, p.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('x', 'r2', '%1', 1)")
	if got, _ := p.Where("bob"); got != "r2" {
		t.Fatalf("bob went to %q", got)
	}
	if why := p.Lacks("ann", "r2"); why != "CPU at 55%" {
		t.Fatalf("r2 with bob's pick: %q", why)
	}
	if got, _ := p.Where("ann"); got != "r1" {
		t.Fatalf("ann went to %q", got)
	}
}

// On a machine with no open session a pick counts as one core busy.
func TestAPickOnAnIdleMachineCountsAsOneCore(t *testing.T) {
	p, _, _ := two(t)
	storetest.Exec(t, p.DB, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	limit(t, p, "r1", 25)
	limit(t, p, "r2", 25)
	if got, _ := p.Where("bob"); got != "r2" {
		t.Fatalf("bob went to %q", got)
	}
	if why := p.Lacks("ann", "r2"); why != "CPU at 35%" {
		t.Fatalf("r2 with bob's pick: %q", why)
	}
}

// An agent's tools are its own: an MCP server of its own or of the shared config whose program a runner lacks keeps it from no runner,
// and runners are not asked about it.
func TestAnAgentsMCPServersDoNotPlaceIt(t *testing.T) {
	p, here, hear := two(t)
	limit(t, p, "m0", 25)
	here.CPU = 50
	p.DB.Exec(`UPDATE agents SET mcp_config = '{"mcpServers": {"pencil": {"command": "/opt/bin/pencil", "args": ["mcp"]}}}' WHERE id = 1`)
	if err := os.MkdirAll(filepath.Dir(paths.MCPConfig(p.Home)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.MCPConfig(p.Home), []byte(`{"mcpServers": {"figma": {"command": "/opt/bin/figma"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	hear("r1", heard{cpu: 30, programs: []string{"pencil", "figma"}})
	if why := p.Lacks("bob", "r2"); why != "" {
		t.Fatalf("r2 without pencil: %q", why)
	}
	if got := start(p, "bob"); got != "r2" {
		t.Fatalf("it went to %q, not r2, the one with the most room", got)
	}
	if got := p.Check(); len(got) != 0 {
		t.Fatalf("runners are asked about %v", got)
	}
}

// With this machine Off a start goes to a runner that is On with room, else to the one least over its limits, and one pinned here goes
// there too; with none that can take it, it starts nowhere: Where says why, as Held does, and holds no slot.
func TestWithThisMachineOffAnAgentStartsElsewhereOrNowhere(t *testing.T) {
	p, _, hear := two(t)
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	if got := start(p, "bob"); got != "r2" {
		t.Fatalf("with this machine Off it went to %q, not r2 with the most room", got)
	}
	limit(t, p, "r1", 25)
	limit(t, p, "r2", 25)
	hear("r2", heard{cpu: 90})
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("with both over it went to %q, not r1, the least over", got)
	}
	storetest.Exec(t, p.DB, "UPDATE agents SET device = 'm0' WHERE id = 1")
	p.Manual = func() bool { return true }
	if got := p.Next("bob"); got != "r1" {
		t.Fatalf("pinned here, this machine Off: %q", got)
	}
	if why := p.Held("bob"); why != "" {
		t.Fatalf("held with r1 and r2 On: %q", why)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0")
	node, held := p.Where("bob")
	if node != "" || !strings.HasPrefix(held, pause.NowhereOn) || !strings.Contains(held, "one: it is set to Off") || p.Held("bob") != held {
		t.Fatalf("every machine Off: %q, held %q, Held %q", node, held, p.Held("bob"))
	}
	if p.reserved["m0"] != 0 || p.picked["a1"].node != "" {
		t.Fatalf("a start held nowhere kept a slot: %v %v", p.reserved, p.picked)
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = 'm0:%1' WHERE agent = 'a1'")
	if why := p.Held("bob"); why != "" || p.CanStart("bob") {
		t.Fatalf("with a session up its work goes to it: held %q", why)
	}
	storetest.Exec(t, p.DB, "UPDATE agent_state SET terminal = NULL WHERE agent = 'a1'")
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 1 WHERE id = 'm0'")
	if got := start(p, "bob"); got != "" || p.Held("bob") != "" {
		t.Fatalf("this machine On again: %q", got)
	}
}

// The machine a terminal failed to open on does not become the agent's, and a pick holds its slot until its terminal opens: two starts
// at once never take the same last one.
func TestAPickHoldsItsSlotAndIsKeptOnlyOnceItsTerminalOpens(t *testing.T) {
	p, _, hear := two(t)
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'm0'")
	p.Limits = func() Limits { return Limits{Sessions: 2} }
	if got, _ := p.Where("bob"); got != "r2" {
		t.Fatalf("bob went to %q", got)
	}
	p.Placed("bob", false)
	var node sql.NullString
	p.DB.QueryRow("SELECT node FROM agent_state WHERE agent = 'a1'").Scan(&node)
	if node.Valid {
		t.Fatalf("a terminal that did not open made %q bob's machine", node.String)
	}
	p.DB.Exec("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(2, 1, 'ann', 'p1', 1)")
	p.DB.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('x', 'r2', '%1', 1)")
	hear("r2", heard{cpu: 10, sessions: 1})
	if got, _ := p.Where("bob"); got != "r2" { // the last of r2's two slots, held while it opens
		t.Fatalf("bob went to %q", got)
	}
	if got, _ := p.Where("ann"); got != "r1" {
		t.Fatalf("ann took %q while bob's start held r2's last slot", got)
	}
}

// On Manual an agent pinned to a device starts there whatever its load; on Auto the pin is kept and not read.
func TestAPinnedAgentOnManualStartsOnItsDevice(t *testing.T) {
	p, _, _ := two(t)
	manual := true
	p.Manual = func() bool { return manual }
	p.DB.Exec("UPDATE agents SET device = 'r1' WHERE id = 1")
	if got := start(p, "bob"); got != "r1" {
		t.Fatalf("an agent pinned to r1 went to %q", got)
	}
	if st, _ := p.Status("bob"); st.Why != "pinned to one" || st.Pin != "r1" {
		t.Fatalf("%+v", st)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 0 WHERE id = 'r1'")
	if got := p.Next("bob"); got != "" {
		t.Fatalf("pinned to r1 on Off, it went to %q", got)
	}
	storetest.Exec(t, p.DB, "UPDATE nodes SET working = 1 WHERE id = 'r1'")
	manual = false
	if st, _ := p.Status("bob"); st.Pin != "r1" || st.Device != "r1" {
		t.Fatalf("on Auto it starts on its last device, the pin kept: %+v", st)
	}
}

// A runner the master holds no link to, or where none of the agent's accounts is logged in, takes none of its sessions: a start goes to
// the other, and with neither left it stays here.
func TestARunnerWithNoLinkOrNoneOfTheAgentsAccountsTakesNoSession(t *testing.T) {
	p, here, _ := two(t)
	limit(t, p, "m0", 25)
	here.CPU = 50
	linked := map[string]bool{"r1": true, "r2": false}
	p.Linked = func(n string) bool { return linked[n] }
	loggedIn := map[string]bool{"r1": false, "r2": true}
	p.Reg.StartsOn = func(agent, n string) bool { return agent == "a1" && loggedIn[n] }
	if why := p.Lacks("bob", "r2"); why != "it is not linked to this master" {
		t.Fatalf("r2: %q", why)
	}
	if why := p.Lacks("bob", "r1"); why != "none of its accounts can start there" {
		t.Fatalf("r1: %q", why)
	}
	if got := p.Next("bob"); got != "" {
		t.Fatalf("with no runner able to take it, it starts here: %q", got)
	}
	linked["r2"] = true
	if got := p.Next("bob"); got != "r2" {
		t.Fatalf("a runner linked with its account logged in takes it: %q", got)
	}
}
