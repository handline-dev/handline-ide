package taskwrites

import (
	"fmt"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
)

// A task handed to the agent that holds its blocker, the blocker on the founder's turn, still waits: it is not doing, so its clock
// pauses and nothing pings its holder to do it.
func TestATaskHandedToTheHolderOfItsBlockerStillWaits(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, timeout_at) VALUES(1, 'build', 'worker', 'manager', 1, 1, 1), (2, 'design', 'other', 'manager', 1, 1, NULL)",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'manager', 'worker', 'build', 'queued', 'task', 10, 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)",
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'look', 'other', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	r := call(t, mk("worker", &fakeTeller{}), `{"jsonrpc":"2.0","id":2,"method":"task.handoff","params":{"task":1,"to":"other","note":"yours","request_id":"h1"}}`)
	if r[0]["result"] == nil {
		t.Fatalf("%v", r[0])
	}
	task, err := dbpkg.GetTask(db, 1)
	if err != nil {
		t.Fatal(err)
	}
	st, err := dbpkg.TaskState(db, task)
	waits, werr := dbpkg.TaskWaits(db, 1)
	if err != nil || werr != nil || st == "doing" || !waits {
		t.Fatalf("the handed task reads %s, waits %v (%v %v)", st, waits, err, werr)
	}
}

// `--blocked-by` on an agent's current task, its blocker held by the same agent, frees the agent for its next task.
func TestBlockingTheCurrentTaskOnATaskOfItsOwnFreesTheHolder(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'build', 'worker', 'manager', 1, 1), (2, 'design', 'worker', 'manager', 1, NULL)",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'manager', 'worker', 'build', 'queued', 'task', 10, 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)")
	f := &fakeTeller{}
	r := call(t, mk("worker", f), `{"jsonrpc":"2.0","id":2,"method":"task.edit","params":{"task":1,"blocked_by":2,"request_id":"b1"}}`)
	if r[0]["result"] == nil || len(f.edited) != 1 || fmt.Sprint(f.edited[0].Freed) != "[worker]" {
		t.Fatalf("%v %+v", r[0], f.edited)
	}
	if count(t, db, "SELECT COUNT(*) FROM agent_state WHERE agent = 'worker' AND current_task IS NULL") != 1 {
		t.Fatal("the blocked task is still its holder's current task")
	}
}
