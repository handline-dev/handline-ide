package reads

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestTaskViewsNameThePersonAndMachineRunningIt(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	worker := teamtest.Key(t, e.Home, "worker")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 1, 'machine')", worker)
	check := func(task map[string]any, person string) {
		t.Helper()
		runs, ok := task["runs_on"].(map[string]any)
		if !ok || runs["person"] != person || runs["device"] != "machine" {
			t.Fatalf("runs_on: %v", task["runs_on"])
		}
	}
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	check(got.(map[string]any), "p1")
	row, _, err := actions.Begin(e.DB, actions.KindTaskMove, "t1", "move", "draining", map[string]any{"to": "target"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	got, err = e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	move, ok := got.(map[string]any)["last_action"].(map[string]any)
	if !ok || move["id"] != row.ID || move["stage"] != "draining" || move["target"] != "target" {
		t.Fatalf("task move: %v", move)
	}
	run(t, e, "UPDATE tasks SET run_as = 'p2' WHERE id = 1")
	listed, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	items := listed.(map[string]any)["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("tasks: %v", items)
	}
	check(items[0].(map[string]any), "p2")
}

func TestTaskViewsShowTheUnpinnedSessionDevice(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	worker := teamtest.Key(t, e.Home, "worker")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, 'p1', 1)", worker)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal, node) VALUES(?, 'IDLE', 1, 1, 'pane', 'remote')", worker)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	task := got.(map[string]any)
	if task["device"] != "remote" || task["runs_on"].(map[string]any)["device"] != "remote" {
		t.Fatalf("task: %v", task)
	}
	ids, err := OfflineTasks(e.DB, "remote")
	if err != nil || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("offline tasks %v: %v", ids, err)
	}
	run(t, e, "UPDATE agent_state SET closed_at = 1 WHERE agent = ?", worker)
	got, err = e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil || got.(map[string]any)["device"] != nil {
		t.Fatalf("closed session task %v: %v", got, err)
	}
}

func TestFailedMoveFollowsItsHolder(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	addAgent(t, e, "other", "")
	worker := teamtest.Key(t, e.Home, "worker")
	other := teamtest.Key(t, e.Home, "other")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, 'p1', 1)", worker)
	move, _, err := actions.Begin(e.DB, actions.KindTaskMove, "t1", "move", "draining", map[string]any{"agent": worker}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(e.DB, move.ID, actions.Failed, "offline", 3); err != nil {
		t.Fatal(err)
	}
	get := func() map[string]any {
		t.Helper()
		got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if get()["last_action"] == nil {
		t.Fatal("move missing for original holder")
	}
	run(t, e, "UPDATE tasks SET owner = ? WHERE id = 1", other)
	if got := get()["last_action"]; got != nil {
		t.Fatalf("old holder's move: %v", got)
	}
	done, _, err := actions.Begin(e.DB, actions.KindTaskMove, "t1", "move again", "draining", map[string]any{"agent": worker}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(e.DB, done.ID, actions.Done, "moved", 5); err != nil {
		t.Fatal(err)
	}
	if got := get()["last_action"]; got == nil {
		t.Fatal("completed move missing for new holder")
	}
}
