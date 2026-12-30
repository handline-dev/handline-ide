package reads

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

type wallDelivery struct{ fakeDelivery }

func (wallDelivery) Wall(db.Q, string, *db.AgentState) (*Wall, error) {
	return &Wall{Account: "acct", Clock: 1700, Assumed: true}, nil
}

func viewOfAgent(t *testing.T, e *Env, name string) map[string]any {
	t.Helper()
	got, err := e.agentsList(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var out struct{ Agents []map[string]any }
	json.Unmarshal(b, &out)
	for _, a := range out.Agents {
		if a["key"] == name {
			return a
		}
	}
	t.Fatalf("%s not listed: %s", name, b)
	return nil
}

func TestAgentViewServesKindTaskCountAndReady(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle"}`)
	// 1 is bob's current task, queued; 2 is a draft that is not current and does not count; 3 is queued and waits.
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', ?, 'p1', 1, 'p1'), (3, 'c', ?, 'p1', 1, 'p1')", bob, bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'b', ?, 'p1', 1)", bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
	v := viewOfAgent(t, e, bob)
	if k, _ := v["kind"].(string); k == "" {
		t.Fatalf("kind %v", v["kind"])
	}
	if v["task_count"] != float64(2) || v["ready"] != true || v["wall"] != nil {
		t.Fatalf("%v", v)
	}

	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(4, 'blocker', 'amy', 'p1', 1)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 4, 1)")
	if v = viewOfAgent(t, e, bob); v["ready"] != false {
		t.Fatalf("an open blocker holds it: %v", v)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id = 4")
	if v = viewOfAgent(t, e, bob); v["ready"] != true {
		t.Fatalf("a done blocker holds nothing: %v", v)
	}
	run(t, e, `UPDATE agent_view SET view = `+"?", `{"name":"`+bob+`","state":"running"}`)
	if v = viewOfAgent(t, e, bob); v["ready"] != false {
		t.Fatalf("a running agent is not ready: %v", v)
	}
	// Ready follows the screen word, read back from the wire word the tick writes: IDLE for idle and no_terminal, which a DONE row, a
	// parked one with nothing behind it and a queued one with background work all write.
	for _, c := range []struct {
		row, wire string
		ready     bool
	}{
		{"IDLE", "idle", true}, {"PARKED", "idle", true}, {"QUEUED", "idle", true}, {"IDLE", "no_terminal", true},
		{"QUEUED", "queued", false}, {"PARKED", "parked", false}, {"RUNNING", "running", false}, {"IDLE", "waiting", false}, {"STALLED", "stalled", false},
	} {
		run(t, e, "UPDATE agent_state SET state = ? WHERE agent = ?", c.row, bob)
		run(t, e, `UPDATE agent_view SET view = json_object('name', `+"?"+`, 'state', ?)`, bob, c.wire)
		if v = viewOfAgent(t, e, bob); v["ready"] != c.ready {
			t.Fatalf("%s row, wire %s: ready %v, want %v", c.row, c.wire, v["ready"], c.ready)
		}
	}
}

func TestAStoredViewThatDoesNotDecodeIsAnError(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, '{not json', 0)`, bob)
	if _, err := e.agentsList(nil, nil); err == nil {
		t.Fatal("served an agent with no name or state")
	}
}

func TestAgentViewServesTheWallTheLifecycleNames(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	e.Delivery = wallDelivery{}
	run(t, e, "INSERT INTO agent_state(agent, state, updated, closed_at) VALUES(?, 'IDLE', 0, 5)", bob)
	w, _ := viewOfAgent(t, e, bob)["wall"].(map[string]any)
	if w["account"] != "acct" || w["assumed"] != true || w["clock"] == nil {
		t.Fatalf("%v", w)
	}
}

func TestAStoredWallStandsWhereNoLifecycleCanSayOtherwise(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle","wall":{"account":"acct","clock":null,"assumed":false}}`)
	if w, _ := viewOfAgent(t, e, bob)["wall"].(map[string]any); w["account"] != "acct" {
		t.Fatalf("%v", w)
	}
}

func TestAgentViewServesItsKindAndNoConfigError(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	v := viewOfAgent(t, e, bob)
	if v["config_error"] != nil || v["kind"] == nil {
		t.Fatalf("%v", v)
	}
}

func TestAgentViewFireIsWhatTheLifecycleSaysForTheAgentsAccount(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	teamtest.Set(t, e.Home, "bob", "vendor", "claude")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle","account":"zeta"}`)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?, 'IDLE', 0, 't')", bob)
	e.Delivery = fakeDelivery{fire: "usage_7d"}
	if got := viewOfAgent(t, e, bob)["fire"]; got != "usage_7d" {
		t.Fatalf("%v", got)
	}
	// With no account there is nothing to read a trigger from; with no lifecycle the stored one stands.
	run(t, e, `UPDATE agent_view SET view = `+"?", `{"name":"`+bob+`","state":"idle"}`)
	if got := viewOfAgent(t, e, bob)["fire"]; got != nil {
		t.Fatalf("%v", got)
	}
	e.Delivery = nil
	run(t, e, `UPDATE agent_view SET view = `+"?", `{"name":"`+bob+`","state":"idle","fire":"context"}`)
	if v := viewOfAgent(t, e, bob); v["fire"] != "context" {
		t.Fatalf("%v", v)
	}
}

func TestAgentViewServesItsLastRequestToTheFounderAndHowManyAreUnseen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	if v := viewOfAgent(t, e, bob); v["last_to_founder"] != nil || v["founder_unread"] != float64(0) {
		t.Fatalf("an agent that never wrote: %v", v)
	}
	for id, ts := range map[int]int{1: 100, 2: 200, 3: 300} {
		run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(?, ?, ?, 'p1', ?, 'queued', 'say', 1)", id, ts, bob, "msg"+string(rune('0'+id)))
	}
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES(?, 1, 0)", "for_you_seen:p1:"+bob)
	v := viewOfAgent(t, e, bob)
	last, _ := v["last_to_founder"].(map[string]any)
	if last["text"] != "msg3" || last["at"] != "1970-01-01T00:05:00Z" || v["founder_unread"] != float64(2) {
		t.Fatalf("%v", v)
	}
}

func TestTaskCountLeavesOutWhatIsNotTheAgentsToDoNow(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle"}`)
	// 1 is bob's current task, 3 waits behind it; 4 is amy's.
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', ?, 'p1', 1, 'p1'), (3, 'c', ?, 'p1', 1, 'p1'), (4, 'blocker', 'amy', 'p1', 1, 'p1')", bob, bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
	count := func(want float64, why string) {
		t.Helper()
		if v := viewOfAgent(t, e, bob); v["task_count"] != want {
			t.Fatalf("%s: task_count %v, want %v", why, v["task_count"], want)
		}
	}
	count(2, "both bob's")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(3, 1, 'p1', 'pick', ?, 1)", bob)
	count(1, "the founder's turn")
	run(t, e, "UPDATE task_turns SET agent = 'amy' WHERE task_id = 3")
	count(1, "another agent's turn")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(3, 2, ?, 'back', 'amy', 2)", bob)
	count(2, "the turn back to bob")
	run(t, e, "DELETE FROM task_turns")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 4, 1)")
	count(1, "blocked by an open task")
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id = 4")
	count(2, "the blocker done")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'pick', ?, 1)", bob)
	count(2, "the held task counts on the founder's turn")
}

// The agents topic sends AgentRows as agent.changed and a client puts it in place of the listed row: it must be that row, field for
// field, or the queue count and the rest drop out of the list until it is read again.
func TestAgentRowsAreTheRowsAgentsListSends(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(`+"?"+`, `+"?"+`, 0)`, bob, `{"name":"`+bob+`","state":"idle"}`)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', ?, 'p1', 1, 'p1'), (3, 'c', ?, 'p1', 1, 'p1')", bob, bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, node) VALUES(?, 'IDLE', 0, 1, 'n1')", bob)
	run(t, e, "INSERT INTO board_requests(ts, requester, target, body, state, kind) VALUES(5, ?, 'p1', 'look', 'landed', 'say')", bob)
	stored, err := e.storedViews()
	if err != nil {
		t.Fatal(err)
	}
	rows, err := e.AgentRows(stored)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(rows[bob])
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	want := viewOfAgent(t, e, bob)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("agent row\n got %v\nwant %v", got, want)
	}
	for _, k := range []string{"task_count", "ready", "kind", "last_to_founder", "founder_unread", "folder", "node"} {
		if _, has := got[k]; !has {
			t.Errorf("the row lacks %s", k)
		}
	}
	if got["task_count"] != float64(2) || got["ready"] != true || got["node"] != "n1" || got["last_to_founder"] == nil {
		t.Fatalf("%v", got)
	}
}

// An agent's machine is its workspace's: a move shows in its row before its next session opens, and an agent that never ran has none.
func TestAnAgentsMachineFollowsItsWorkspaceAfterAMove(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "ann", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, node) VALUES(?, 'IDLE', 0, 'n1')", bob)
	nodeOf := func(name string) any {
		t.Helper()
		rows, err := e.AgentRows(nil)
		if err != nil {
			t.Fatal(err)
		}
		return rows[teamtest.Key(t, e.Home, name)]["node"]
	}
	if nodeOf("bob") != "n1" {
		t.Fatalf("before the move: %v", nodeOf("bob"))
	}
	run(t, e, "UPDATE workspaces SET machine = 'n2' WHERE id = (SELECT workspace FROM agents WHERE 'a' || id = ?)", bob)
	if nodeOf("bob") != "n2" {
		t.Fatalf("after the move: %v", nodeOf("bob"))
	}
	if nodeOf("ann") != nil {
		t.Fatalf("an agent that never ran: %v", nodeOf("ann"))
	}
}

func TestAnAgentsMachineFollowsItsSessionThenTask(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "UPDATE workspaces SET machine = 'workspace' WHERE id = (SELECT workspace FROM agents WHERE 'a' || id = ?)", bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 1, 'task')", bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, node, terminal, current_task) VALUES(?, 'RUNNING', 1, 'session', '%1', 1)", bob)
	check := func(want string) {
		t.Helper()
		rows, err := e.AgentRows(nil)
		if err != nil || rows[bob]["node"] != want {
			t.Fatalf("node: %v, want %s: %v", rows[bob]["node"], want, err)
		}
	}
	check("session")
	run(t, e, "UPDATE agent_state SET terminal = NULL WHERE agent = ?", bob)
	check("task")
	run(t, e, "UPDATE tasks SET done_evidence = 'done', done_at = 2 WHERE id = 1")
	check("workspace")
}

// A roster that cannot be read is an error: an empty list would tell the agents topic that every agent left.
func TestAgentRowsOfAnUnreadableRosterIsAnError(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	broken := t.TempDir()
	if err := os.Mkdir(filepath.Join(broken, "db.sqlite"), 0o755); err != nil { // a database file that cannot be opened
		t.Fatal(err)
	}
	e.Home = broken
	if rows, err := e.AgentRows(nil); err == nil {
		t.Fatalf("no error, %d rows", len(rows))
	}
}

// An agent carries the newest of its start and a takeover of a chat, with how it ended, and the agents topic watches the table that holds it.
func TestAnAgentCarriesTheLastOfItsStartAndItsChatTakeover(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, 0)`, bob, `{"name":"`+bob+`","state":"idle"}`)
	if v := viewOfAgent(t, e, bob); v["last_action"] != nil {
		t.Fatalf("an agent before any: %v", v["last_action"])
	}
	run(t, e, `INSERT INTO actions(id, kind, subject, state, stage, said, started_at, ended_at) VALUES(1, 'agent_start', ?, 'failed', 'start', 'ann/bob is registered; starting it failed: diverged', 10, 11)`, bob)
	if a, _ := viewOfAgent(t, e, bob)["last_action"].(map[string]any); a["kind"] != "agent_start" || a["state"] != "failed" || a["said"] == "" {
		t.Fatalf("how its start ended, once the window is closed: %v", a)
	}
	run(t, e, `INSERT INTO actions(id, kind, subject, state, stage, started_at) VALUES(2, 'continue_chat', ?, 'running', 'note', 20)`, bob)
	if a, _ := viewOfAgent(t, e, bob)["last_action"].(map[string]any); a["kind"] != "continue_chat" || a["state"] != "running" {
		t.Fatalf("the newer takeover replaces the start: %v", a)
	}
}
