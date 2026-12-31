package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestHandoffMovesTheTaskToItsNewOwnerWithOneRequestAndRetiresTheOldOnes(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, run_as) VALUES(1, 'build', 'worker', 'manager', 1, 1, 'p1'), (2, 'wait', 'other', 'manager', 1, NULL, NULL)",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'manager', 'worker', 'build', 'queued', 'task', 10, 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	line := func(id int, task int, to, note, rid string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.handoff","params":{"task":%d,"to":%q,"note":%q,"request_id":%q}}`, id, task, to, note, rid)
	}
	code := func(r map[string]any) any { return r["error"].(map[string]any)["data"].(map[string]any)["code"] }
	f := &fakeTeller{}
	r := call(t, mk("worker", f),
		line(2, 1, "nobody", "x", "w1"), line(3, 1, "worker", "x", "w2"), line(4, 9, "other", "x", "w4"))
	if code(r[0]) != "not_found" || code(r[1]) != "refused" || code(r[2]) != "not_found" {
		t.Fatalf("%v", r)
	}
	if len(f.handed) != 0 || count(t, db, "SELECT COUNT(*) FROM requests") != 1 {
		t.Fatal("a refused handoff sends nothing")
	}

	r = call(t, mk("worker", f), line(2, 1, "other", "built; test it", "h1"), line(3, 1, "other", "built; test it", "h1"))
	res := r[0]["result"].(map[string]any)
	if res["said"] != "T1 handed to other: queued as #11 for other\npushed\n"+LetGo {
		t.Fatalf("%v", r[0])
	}
	if r[1]["result"].(map[string]any)["replayed"] != true || len(f.handed) != 1 {
		t.Fatalf("a retry replays and hands nothing twice: %v", r[1])
	}
	h := f.handed[0]
	if h.Task != 1 || h.RID != 11 || h.From != "worker" || h.To != "other" || !h.WasCurrent || len(h.Retired) != 1 {
		t.Fatalf("%+v", h)
	}
	for q, want := range map[sqltext.SQL]int{
		"SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = 'other' AND edited_by = 'worker' AND sent_at IS NOT NULL AND run_as IS NULL": 1,
		"SELECT COUNT(*) FROM requests WHERE id = 10 AND state <> 'queued' AND queue_order IS NULL":                                       1,
		"SELECT COUNT(*) FROM task_requests WHERE task_id = 1 AND request_id = 11":                                                        1,
		"SELECT COUNT(*) FROM requests WHERE id = 11 AND send_now IS NOT NULL":                                                            1,
		"SELECT COUNT(*) FROM agent_state WHERE agent = 'worker' AND current_task IS NULL":                                                1,
		"SELECT COUNT(*) FROM agent_state WHERE agent = 'other' AND current_task = 1":                                                     1,
		"SELECT COUNT(*) FROM task_blocks WHERE task_id = 2 AND blocks_on = 1":                                                            1,
		"SELECT COUNT(*) FROM events WHERE kind = 'task_handoff' AND json_extract(payload, '$.note') = 'built; test it'":                  1,
	} {
		if got := count(t, db, q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}

	f = &fakeTeller{deny: "no edge from other to worker"}
	r = call(t, mk("other", f), line(2, 1, "worker", "back", "d1"))
	if code(r[0]) != "refused" || count(t, db, "SELECT COUNT(*) FROM requests WHERE state = 'denied'") != 1 || count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = 'other'") != 1 {
		t.Fatalf("a denied ask leaves its denial row and the task where it was: %v", r[0])
	}

	f = &fakeTeller{}
	r = call(t, mk("other", f), line(2, 1, "worker", "", "e1"))
	if _, ok := r[0]["result"]; !ok || len(f.handed) != 1 || count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_handoff' AND json_extract(payload, '$.note') = ''") != 1 {
		t.Fatalf("a handoff needs no note: %v", r[0])
	}
}

func TestHandoffRefusesANoteThatIsNotText(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'build', 'worker', 'manager', 1, 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)")
	r := call(t, mk("worker", &fakeTeller{}), `{"jsonrpc":"2.0","id":2,"method":"task.handoff","params":{"task":1,"to":"manager","note":7,"request_id":"h1"}}`)
	if e := errText(r[0]); e != "note is text" {
		t.Fatalf("%v", r[0])
	}
}

func TestHandOffAsDaemonMovesTheTaskAndTellsOnlyWhenItWasAccepted(t *testing.T) {
	t.Parallel()
	db, home, _ := discardEnvHome(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'build', 'worker', 'manager', 1, 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)")
	const owner = "SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = 'manager'"

	f := &fakeTeller{deny: "no edge from daemon to manager"}
	if err := HandOffAsDaemon(db, home, f, 1, teamtest.Key(t, home, "manager"), "held after being asked"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("a refused handoff is an error: %v", err)
	}
	if len(f.handed) != 0 || count(t, db, owner) != 0 {
		t.Fatalf("a refused handoff neither moves the task nor tells: %v", f.handed)
	}

	f = &fakeTeller{db: db}
	if err := HandOffAsDaemon(db, home, f, 1, teamtest.Key(t, home, "manager"), "held after being asked"); err != nil {
		t.Fatal(err)
	}
	if len(f.handed) != 1 || f.handed[0].From != "worker" || f.handed[0].To != "manager" || count(t, db, owner) != 1 {
		t.Fatalf("handed on and told once: %+v", f.handed)
	}
	if count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_handoff' AND json_extract(payload, '$.note') = 'held after being asked'") != 1 {
		t.Fatal("the note is kept")
	}
}

func TestHandingATaskToTheAgentOnItsOneTurnMakesItTheOwnerAndTellsItWithASay(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'faces', 'manager', 'other', 1, 1), (2, 'deep', 'manager', 'other', 1, 1)",
		"INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'worker', 'draw them', 'manager', 1), "+
			"(2, 1, 'other', 'look', 'manager', 1), (2, 2, 'worker', 'fix', 'other', 1)",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'other', 'manager', 'faces', 'queued', 'task', 10, 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'RUNNING', 1, 1)")
	line := `{"jsonrpc":"2.0","id":2,"method":"task.handoff","params":{"task":1,"to":"worker","note":"yours","request_id":"g1"}}`
	f := &fakeTeller{}
	if r := call(t, mk("worker", f), strings.Replace(line, "g1", "g0", 1))[0]; r["error"] == nil {
		t.Fatalf("the agent on the turn does not hand the task to itself: %v", r)
	}
	deep := strings.NewReplacer(`"task":1`, `"task":2`, "g1", "g2").Replace(line)
	if r := call(t, mk("manager", f), deep)[0]; r["error"] == nil {
		t.Fatalf("a turn under the top keeps the refusal: %v", r)
	}
	r := call(t, mk("manager", f), line)[0]
	if _, ok := r["result"]; !ok || len(f.handed) != 1 || f.handed[0].RID != 11 || f.handed[0].From != "manager" {
		t.Fatalf("%v %+v", r, f.handed)
	}
	for q, want := range map[sqltext.SQL]int{
		"SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = 'worker'":                                                        1,
		"SELECT COUNT(*) FROM task_turns WHERE task_id = 1":                                                                   0,
		"SELECT COUNT(*) FROM requests WHERE id = 11 AND target = 'worker' AND kind = 'say' AND body LIKE '%yours now%yours'": 1,
		"SELECT COUNT(*) FROM requests WHERE kind = 'task'":                                                                   1,
		"SELECT COUNT(*) FROM requests WHERE id = 10 AND state <> 'queued'":                                                   1,
		"SELECT COUNT(*) FROM agent_state WHERE agent = 'worker' AND current_task = 1":                                        1,
		"SELECT COUNT(*) FROM events WHERE kind = 'task_handoff' AND json_extract(payload, '$.to') = 'worker'":                1,
	} {
		if got := count(t, db, q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
}

func TestAHandoffLeavesTheOldAgentsDeviceWithItUnlessAPersonChoseIt(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, device) VALUES(1, 'placed', 'worker', 'manager', 1, 1, 'n1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, device, device_by) VALUES(2, 'chosen', 'worker', 'manager', 1, 1, 'n1', 'p1')",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('worker', 'IDLE', 1, 1)")
	line := func(id, task int) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.handoff","params":{"task":%d,"to":"other","note":"x","request_id":"r%d"}}`, id, task, id)
	}
	call(t, mk("worker", &fakeTeller{}), line(2, 1), line(3, 2))
	if got := count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = 'other' AND device IS NULL"); got != 1 {
		t.Errorf("a device nobody chose stays with the old agent: %d", got)
	}
	if got := count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 2 AND owner = 'other' AND device = 'n1' AND device_by = 'p1'"); got != 1 {
		t.Errorf("a device a person chose goes with the task: %d", got)
	}
}
