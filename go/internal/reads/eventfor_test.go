package reads

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAgentWaitsAndEventsUseEachReadersLater(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle', 'status', json_object('state', 'waiting', 'reason', 'task', 'text', 'waiting', 'tasks', json_array(2, 3))), 0)`, bob, bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'mine', ?, 'p1', 1, 'p1', 1), (2, 'first', 'amy', 'amy', 1, 'amy', 1), (3, 'second', 'amy', 'amy', 1, 'amy', 1)", bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (1, 3, 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'look', 'amy', 1), (3, 1, 'p2', 'look', 'amy', 1)")
	until := stamp(time.Now().Add(time.Hour).Unix())
	deferNav(t, e, `{"task:2":{"until":"`+until+`"}}`)
	before, err := e.OthersFields()
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, `INSERT INTO prefs(person, nav, updated_at) VALUES('p2', ?, 0)`, `{"later":{"task:3":{"until":"`+until+`","at":"`+stamp(time.Now().Unix())+`"}}}`)
	after, err := e.OthersFields()
	if err != nil || before[bob] == after[bob] {
		t.Fatalf("second person's Later did not change event signature: %v", err)
	}
	check := func(person, want string) map[string]any {
		t.Helper()
		view := viewOfAgent(t, e.For(person), bob)
		waits := view["waits_on"].(map[string]any)["tasks"].([]any)
		if len(waits) != 1 || fmt.Sprint(waits[0].(map[string]any)["task"]) != want || fmt.Sprint(view["status"].(map[string]any)["tasks"]) != "["+want+"]" {
			t.Fatalf("%s waits: %v, status: %v", person, waits, view["status"])
		}
		return view
	}
	owner := check("p1", "3")
	check("p2", "2")
	data, err := json.Marshal(owner)
	if err != nil {
		t.Fatal(err)
	}
	event := e.EventFor("p2", &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &bob, Data: data})
	var view map[string]any
	if event == nil || json.Unmarshal(event.Data, &view) != nil {
		t.Fatal("no event for second person")
	}
	if got := fmt.Sprint(view["status"].(map[string]any)["tasks"]); got != "[2]" {
		t.Fatalf("event status lost owner's deferred task: %s", got)
	}
	if got := fmt.Sprint(view["waits_on"].(map[string]any)["tasks"].([]any)[0].(map[string]any)["task"]); got != "2" {
		t.Fatalf("event waits lost owner's deferred task: %s", got)
	}
}

func TestAgentServerPagesAcrossUpgrade(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	const previous = `{"servers":[
		{"port":3000,"address":"127.0.0.1","command":"old server","pid":21,"since":"2025-01-01T00:00:00Z"},
		{"port":3001,"address":"127.0.0.1","command":"page","pid":22,"since":"2025-01-01T00:00:00Z","page":true},
		{"port":3002,"address":"127.0.0.1","command":"listener","pid":23,"since":"2025-01-01T00:00:00Z","page":false}
	]}`
	current := strings.Replace(previous, `"command":"old server"`, `"command":"old server","page":false`, 1)
	var want map[string]any
	if err := json.Unmarshal([]byte(current), &want); err != nil {
		t.Fatal(err)
	}
	expectedJSON, err := json.Marshal(want["servers"])
	if err != nil {
		t.Fatal(err)
	}
	check := func(label string, row map[string]any) {
		t.Helper()
		actualJSON, err := json.Marshal(row["servers"])
		if err != nil || string(actualJSON) != string(expectedJSON) {
			t.Errorf("%s servers = %v, want %v", label, row["servers"], want["servers"])
		}
	}

	run(t, e, "INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, 1)", bob, previous)
	server := rpc.NewServer(nil, "x", 0, "local", func(string, ...any) {})
	Register(server, *e)
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	list, err := server.Dispatch(owner, "t", "", "agents.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range list.(map[string]any)["agents"].([]map[string]any) {
		if row["key"] == bob {
			check("agents.list", row)
			found = true
		}
	}
	if !found {
		t.Fatal("agents.list has no bob")
	}
	detail, err := server.Dispatch(owner, "t", "", "agent.get", map[string]any{"agent": bob})
	if err != nil {
		t.Fatal(err)
	}
	check("agent.get", detail.(map[string]any))

	logged := &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &bob, Data: json.RawMessage(previous)}
	for _, person := range []string{"p1", "p2", ""} {
		replay := e.EventFor(person, logged)
		if replay == nil {
			t.Fatalf("viewer %q would receive the original event", person)
		}
		var row map[string]any
		if err := json.Unmarshal(replay.Data, &row); err != nil {
			t.Fatal(err)
		}
		check(fmt.Sprintf("agent.changed for viewer %q", person), row)
	}
	if string(logged.Data) != previous {
		t.Fatal("rendering modified the logged event")
	}
}

// An agent.changed row reaches Kim with what the agent last said to her and how much of it she has not seen, not the owner's; the owner
// reads it as logged.
func TestAnAgentEventCarriesEachPersonsOwnLastWordAndUnseen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, ?, 'p2', 'for Kim', 'queued', 'ask')", bob)
	logged := &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &bob,
		Data: json.RawMessage(`{"key":"x","last_to_founder":{"text":"the owner's"},"founder_unread":3,"founder_seen":9}`)}
	if e.EventFor("p1", logged) != nil {
		t.Error("the owner's event was rendered again")
	}
	mine := e.EventFor("p2", logged)
	var view map[string]any
	if mine == nil || json.Unmarshal(mine.Data, &view) != nil {
		t.Fatalf("Kim's event: %v", mine)
	}
	last, _ := view["last_to_founder"].(map[string]any)
	if last["text"] != "for Kim" || view["founder_unread"] != float64(1) || view["founder_seen"] != float64(0) || view["key"] != "x" {
		t.Errorf("Kim's row: %v", view)
	}
}

// The task rows of a chat.line event carry Kim's own unread count; the owner reads the event as logged.
func TestAChatLineCarriesEachPersonsOwnUnreadOfItsTasks(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'one', ?, 'p1', 1)", bob)
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p1', 'by the owner', 1)")
	line := &stream.Event{Topic: "chat", Type: "chat.line", Agent: &bob, Data: json.RawMessage(`{"item":{"id":5},"tasks":[{"id":1,"unread":0}]}`)}
	if e.EventFor("p1", line) != nil {
		t.Error("the owner's event was rendered again")
	}
	mine := e.EventFor("p2", line)
	if mine == nil {
		t.Fatal("Kim's is the owner's")
	}
	var d struct {
		Item  struct{ ID int }
		Tasks []struct{ ID, Unread int }
	}
	if err := json.Unmarshal(mine.Data, &d); err != nil || d.Item.ID != 5 || len(d.Tasks) != 1 || d.Tasks[0].ID != 1 || d.Tasks[0].Unread != 1 {
		t.Errorf("Kim's line: %s %v", mine.Data, err)
	}
}

// agents.list and agent.get answer Kim with what bob last said to her and how far she has seen it, as her agent.changed rows do, not
// the owner's.
func TestAgentReadsCarryTheCallersOwnLastWordAndSeen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind) VALUES(3, 1, ?, 'p2', 'seen by Kim', 'queued', 'ask'), "+
		"(4, 2, ?, 'p1', 'for the owner', 'queued', 'ask'), (5, 3, ?, 'p2', 'for Kim', 'queued', 'ask')", bob, bob, bob)
	run(t, e, "INSERT INTO cursors(name, row_id, updated) VALUES(?, 3, 1), (?, 4, 1)", db.ForYouSeenOf("p2")+bob, db.ForYouSeenOf("p1")+bob)
	s := rpc.NewServer(nil, "x", 0, "local", func(string, ...any) {})
	Register(s, *e)
	kim := rpc.Caller{Kind: "person", Key: "p2", Role: "member"}
	check := func(method string, row map[string]any) {
		t.Helper()
		last, _ := row["last_to_founder"].(map[string]any)
		if last["text"] != "for Kim" || fmt.Sprint(row["founder_seen"]) != "3" || fmt.Sprint(row["founder_unread"]) != "1" {
			t.Errorf("%s for Kim: last %v, seen %v, unread %v", method, last, row["founder_seen"], row["founder_unread"])
		}
	}
	got, err := s.Dispatch(kim, "t", "", "agents.list", nil)
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, a := range got.(map[string]any)["agents"].([]map[string]any) {
		if a["key"] == bob {
			check("agents.list", a)
			listed = true
		}
	}
	if !listed {
		t.Fatal("agents.list has no bob")
	}
	one, err := s.Dispatch(kim, "t", "", "agent.get", map[string]any{"agent": bob})
	if err != nil {
		t.Fatal(err)
	}
	check("agent.get", one.(map[string]any))
}

func TestAnAgentLoginNeedIsRedactedForOtherPeopleAndAgentSubscribers(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	logged := &stream.Event{Topic: "agents", Type: "agent.changed", Agent: &bob,
		Data: json.RawMessage(`{"owner":"p1","needs_login":{"machine":"runner","vendor":"claude","accounts":["primary"]}}`)}
	if e.EventFor("p1", logged) != nil {
		t.Fatal("the owner should receive the original need")
	}
	for _, person := range []string{"p2", ""} {
		mine := e.EventFor(person, logged)
		if mine == nil {
			t.Fatalf("viewer %q would receive the original event", person)
		}
		row, ok := decoded(mine)
		if !ok || row["needs_login"] != nil {
			t.Fatalf("viewer %q got %s", person, mine.Data)
		}
	}
}
