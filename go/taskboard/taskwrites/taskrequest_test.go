package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// Each new task is given the founder request it serves (db.SetTaskRequest), and a later task of none that a task of a request is made to
// wait on joins that request.
func TestEachTaskIsTaggedWithTheFounderRequestItServes(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(3, 'request', 'manager', 'p1', 1, 3), (2, 'ops', 'other', 'gp', 1, NULL)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('manager', 'busy', 3, 1), ('other', 'busy', 2, 1)")
	line := func(method string, id int, params, rid string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s,"request_id":%q}}`, id, method, params, rid)
	}
	newTask := func(id int, title, extra string) string {
		return line("task.new", id, fmt.Sprintf(`"owner":"worker","title":%q,"body":"b"%s`, title, extra), title)
	}
	ok := func(r []map[string]any) {
		t.Helper()
		for _, x := range r {
			if x["error"] != nil {
				t.Fatalf("%v", x)
			}
		}
	}
	idOf := func(title string) (id int64) {
		db.QueryRow("SELECT id FROM tasks WHERE title = ?", title).Scan(&id)
		return id
	}
	check := func(title string, want any) {
		t.Helper()
		var got any
		db.QueryRow("SELECT request FROM tasks WHERE title = ?", title).Scan(&got)
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: request %v, want %v", title, got, want)
		}
	}

	ok(call(t, mk("", &fakeTeller{}), newTask(2, "founder's", "")))
	ok(call(t, mk("manager", &fakeTeller{}), newTask(2, "child", `,"parent":2`), newTask(3, "held", `,"no_parent":true`), newTask(4, "serves 3", `,"parent":3`)))
	ok(call(t, mk("other", &fakeTeller{}), newTask(2, "own work", "")))
	check("founder's", idOf("founder's")) // its own
	check("child", nil)                   // its parent's, none
	check("held", nil)                    // not the held task's: an agent's own work
	check("serves 3", 3)                  // its parent's
	check("own work", nil)                // none

	// a task of request 3 made to wait on a later task of none brings it in; an earlier task of none stays as it is.
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(100, 'audit', 'other', 'gp', 1)")
	ok(call(t, mk("manager", &fakeTeller{}),
		line("task.edit", 2, fmt.Sprintf(`"task":%d,"blocked_by":100`, idOf("serves 3")), "e1"),
		line("task.edit", 3, `"task":3,"blocked_by":2`, "e2")))
	check("audit", 3)
	check("ops", nil)
	ok(call(t, mk("manager", &fakeTeller{}), newTask(2, "under audit", `,"parent":100`)))
	check("under audit", 3)

	// a task that answers to the founder is its own request whoever opens it; one the founder opens for an agent to answer to is not.
	ok(call(t, mk("manager", &fakeTeller{}), newTask(2, "for the owner", `,"reporter":"human","no_parent":true`)))
	exec(t, db, "INSERT INTO agent_state(agent, state, current_task, updated) VALUES('p1', 'idle', 3, 1)")
	ok(call(t, mk("", &fakeTeller{}), newTask(2, "for manager", `,"reporter":"manager"`)))
	check("for the owner", idOf("for the owner"))
	check("for manager", nil)

	// request names the task whose founder request the new one serves, instead of the held request's default parent; refused for a task
	// that serves none, and with parent.
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request) VALUES(50, 'founder asked', 'other', 'p1', 1, 50, 7)",
		"UPDATE agent_state SET current_task = 50 WHERE agent = 'manager'",
		// a founder's top message in manager's turn, which could make the task its own request
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(60, 'p1', 'manager', 'm', 'landed', 'say', 1, 1, 1)")
	ok(call(t, mk("manager", &fakeTeller{}), newTask(2, "relayed", `,"request":`+fmt.Sprint(idOf("serves 3")))))
	check("relayed", 3)
	var relayedParent, relayedOrigin any
	if err := db.QueryRow("SELECT parent_task, from_request FROM tasks WHERE title = 'relayed'").Scan(&relayedParent, &relayedOrigin); err != nil {
		t.Fatal(err)
	}
	if relayedParent != nil || relayedOrigin != nil {
		t.Errorf("relayed hangs under the held request or claims the turn's message: parent %v from_request %v", relayedParent, relayedOrigin)
	}
	var serves int64 // the review record reads it: a task opened to serve the founder's comment on a task after his OK
	db.QueryRow("SELECT json_extract(payload, '$.serves') FROM events WHERE kind = 'task_new' AND json_extract(payload, '$.task_id') = ?", idOf("relayed")).Scan(&serves)
	if serves != idOf("serves 3") {
		t.Errorf("relayed's task_new serves %d, want %d", serves, idOf("serves 3"))
	}
	for extra, want := range map[string]string{
		`,"request":` + fmt.Sprint(idOf("own work")): "serves no owner request",
		`,"request":3,"parent":3`:                    "request and parent together",
		`,"request":99999`:                           "there is no T99999",
	} {
		if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "refused", extra)); !strings.Contains(fmt.Sprint(r[0]), want) {
			t.Errorf("%s: %v, want %q", extra, r[0], want)
		}
	}
	exec(t, db, "UPDATE agent_state SET current_task = 3 WHERE agent = 'manager'")

	// a blocker that serves another request stays in it.
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(200, 'other audit', 'other', 'p1', 1, 200)")
	ok(call(t, mk("manager", &fakeTeller{}), line("task.edit", 2, fmt.Sprintf(`"task":%d,"blocked_by":200`, idOf("serves 3")), "e3")))
	check("other audit", 200)
}

// Rule a: the first task an agent opens after a founder's message in its turn, when no parent gives it a request; the held task gives none.
func TestATaskOpenedInTheTurnOfAFounderMessageIsItsRequest(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request) VALUES(3, 'held request', 'other', 'p1', 1, 3, NULL), "+
			"(4, 'made from 9', 'gp', 'p1', 1, 4, 9)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('other', 'busy', 3, 1)",
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop'), (10, 'other', 'Stop'), (10, 'gp', 'Stop')",
		// 5 landed before manager's last Stop; 7 in its turn, top-level; 8 to other in its turn; 9 to gp, already T4.
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES"+
			"(5, 'p1', 'manager', 'old', 'landed', 'say', 5, 5, 1), (7, 'p1', 'manager', 'new ask', 'landed', 'say', 11, 11, 1), "+
			"(8, 'p1', 'other', 'another', 'landed', 'say', 11, 11, 1), (9, 'p1', 'gp', 'made', 'landed', 'say', 11, 11, 1)")
	newTask := func(id int, title string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.new","params":{"owner":"worker","title":%q,"body":"b","request_id":%q}}`, id, title, title)
	}
	row := func(title string) string {
		var req, from, parent any
		if err := db.QueryRow("SELECT request, from_request, parent_task FROM tasks WHERE title = ?", title).Scan(&req, &from, &parent); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(req, from, parent)
	}
	if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "first")); r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	var firstID int64
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'first'").Scan(&firstID)
	if got, want := row("first"), fmt.Sprintf("%d 7 <nil>", firstID); got != want {
		t.Fatalf("first task before promotion: %s, want %s", got, want)
	}
	for _, c := range []struct{ agent, title string }{{"manager", "second"}, {"manager", "third"}, {"other", "held gives none"}, {"gp", "already a task"}} {
		if r := call(t, mk(c.agent, &fakeTeller{}), newTask(2, c.title)); r[0]["error"] != nil {
			t.Fatalf("%v", r[0])
		}
	}
	var first, held, story int64
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'first'").Scan(&first)
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'held gives none'").Scan(&held)
	_ = qrow(db, "SELECT id FROM tasks WHERE from_request = 7").Scan(&story)
	for title, want := range map[string]string{
		"first":           fmt.Sprintf("%d <nil> %d", story, story),
		"second":          fmt.Sprintf("%d <nil> %d", story, story),
		"third":           fmt.Sprintf("%d <nil> %d", story, story),
		"held gives none": fmt.Sprintf("%d 8 <nil>", held),
		"already a task":  "4 <nil> <nil>",
	} {
		if got := row(title); got != want {
			t.Errorf("%s: request from_request parent = %s, want %s", title, got, want)
		}
	}

	// A reply in 7's thread, in manager's next turn, joins 7's request; a reply in a thread nothing holds is no request.
	exec(t, db, "UPDATE tasks SET created_at = 12 WHERE opened_by = 'manager'", "INSERT INTO events(ts, agent, kind) VALUES(20, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) VALUES"+
			"(101, 'manager', 'p1', 'plan?', 'landed', 'say', 21, 21, 0, 7), (102, 'p1', 'manager', 'yes, go ahead', 'landed', 'say', 22, 22, 1, 101)")
	if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "reply")); r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	if got, want := row("reply"), fmt.Sprintf("%d <nil> %d", story, story); got != want {
		t.Errorf("reply: %s, want %s", got, want)
	}
	exec(t, db, "UPDATE tasks SET created_at = 23 WHERE title = 'reply'", "INSERT INTO events(ts, agent, kind) VALUES(30, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) VALUES"+
			"(200, 'p1', 'manager', 'about 5', 'landed', 'say', 31, 31, 1, 5)")
	if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "loose reply")); r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	var loose int64
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'loose reply'").Scan(&loose)
	if got, want := row("loose reply"), fmt.Sprintf("%d 200 <nil>", loose); got != want {
		t.Errorf("loose reply: %s", got)
	}
}

func TestMessageRequestSkipsExplicitlyUnparentedAndCheckTasks(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)",
		"INSERT INTO agents(id, workspace, name, role, owner, created_at) VALUES(7, 1, 'other', 'check', 'p1', 0)",
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)")
	srv := mk("manager", &fakeTeller{})
	for _, tc := range []struct{ title, owner, extra string }{
		{"unparented", "worker", `,"no_parent":true`},
		{"check", "other", ""},
		{"person's task", "worker", `,"reporter":"human"`},
		{"work", "worker", ""},
	} {
		line := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":%q,"title":%q,"body":"b","request_id":%q%s}}`, tc.owner, tc.title, tc.title, tc.extra)
		result := call(t, srv, line)
		if result[0]["error"] != nil {
			t.Fatalf("%s: %v", tc.title, result[0])
		}
		if tc.title == "person's task" && strings.Contains(fmt.Sprint(result[0]["result"]), "--no-parent") {
			t.Error("a person's task was described as inferred from the message")
		}
	}
	for _, title := range []string{"unparented", "check"} {
		var request, origin any
		if err := db.QueryRow("SELECT request, from_request FROM tasks WHERE title=?", title).Scan(&request, &origin); err != nil {
			t.Fatal(err)
		}
		if request != nil || origin != nil {
			t.Errorf("%s took request %v origin %v", title, request, origin)
		}
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE title=? AND request=id AND from_request IS NULL", "person's task") != 1 {
		t.Error("the person's task should be its own request without claiming the message")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE title='work' AND request=id AND from_request=7") != 1 {
		t.Fatal("work did not take the message")
	}
}

func TestPromotingMessageKeepsFirstTasksWaits(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_at, request, from_request, own_part, parent_task) VALUES(10, 'first', 'worker', 'manager', 12, 12, 10, 7, 'open', NULL), (11, 'child', 'other', 'worker', 13, 13, 10, NULL, NULL, 10), (12, 'beside', 'other', 'manager', 13, 13, 10, NULL, NULL, NULL), (13, 'blocker', 'other', 'worker', 13, 13, 10, NULL, NULL, 10)",
		"UPDATE tasks SET reporter='other' WHERE id=10",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(10, 13, 13)")
	srv := mk("manager", &fakeTeller{})
	line := `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, srv, line); result[0]["error"] != nil {
		t.Fatalf("second: %v", result[0])
	}
	var story int64
	if err := db.QueryRow("SELECT id FROM tasks WHERE from_request=7").Scan(&story); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{10, 11, 12, 13} {
		if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=? AND request=?", id, story) != 1 {
			t.Errorf("task %d does not serve story %d", id, story)
		}
	}
	for _, id := range []int{10, 11} {
		if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=? AND parent_task=?", id, story) != 1 {
			t.Errorf("task %d did not move under story %d", id, story)
		}
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=13 AND parent_task=10") != 1 || count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id=10 AND blocks_on=13") != 1 {
		t.Error("the explicit child wait did not stay with the first task")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=10 AND reporter='other'") != 1 {
		t.Error("promotion changed the first task's reporter")
	}
}

func TestRefusedSecondTaskDoesNotPromoteMessage(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_at, request, from_request, own_part) VALUES(10, 'first', 'worker', 'manager', 12, 12, 10, 7, 'open')")
	srv := mk("manager", &fakeTeller{deny: "no"})
	line := `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, srv, line); result[0]["error"] == nil {
		t.Fatalf("second was accepted: %v", result[0])
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=10 AND request=10 AND from_request=7 AND parent_task IS NULL AND own_part='open'") != 1 || count(t, db, "SELECT COUNT(*) FROM tasks") != 1 {
		t.Fatal("refusal changed the first task or created a story")
	}
}

func TestPromotedStoryTracksRemainingWork(t *testing.T) {
	for _, tc := range []struct {
		name, extra, part string
		first             sqltext.SQL
		waits             int
	}{
		{"first done, second queued", "", "done", "UPDATE tasks SET queued_at=12, done_at=14, done_evidence='done' WHERE id=10", 1},
		{"first done, second draft", `,"draft":true`, "open", "UPDATE tasks SET queued_at=12, done_at=14, done_evidence='done' WHERE id=10", 0},
		{"both drafts", `,"draft":true`, "open", "SELECT 1", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mk := discardEnv(t)
			exec(t, db,
				"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
				"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
				"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request, own_part) VALUES(10, 'first', 'worker', 'manager', 12, 10, 7, 'open')", tc.first)
			line := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"%s}}`, tc.extra)
			if result := call(t, mk("manager", &fakeTeller{}), line); result[0]["error"] != nil {
				t.Fatalf("second: %v", result[0])
			}
			var story int64
			var part string
			if err := db.QueryRow("SELECT id, own_part FROM tasks WHERE from_request=7").Scan(&story, &part); err != nil {
				t.Fatal(err)
			}
			if part != tc.part || count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id=?", story) != tc.waits {
				t.Errorf("story part %q waits %d; want %q waits %d", part, count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id=?", story), tc.part, tc.waits)
			}
		})
	}
}

func TestTakingFirstMessageTaskOutLetsNextTaskClaimMessage(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request, own_part, reporter) VALUES(10, 'first', 'worker', 'manager', 12, 10, 7, 'open', 'other')")
	srv := mk("manager", &fakeTeller{})
	edit := `{"jsonrpc":"2.0","id":1,"method":"task.edit","params":{"task":10,"no_parent":true,"request_id":"edit"}}`
	if result := call(t, srv, edit); result[0]["error"] != nil {
		t.Fatalf("take out: %v", result[0])
	}
	line := `{"jsonrpc":"2.0","id":2,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, srv, line); result[0]["error"] != nil {
		t.Fatalf("second: %v", result[0])
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id=10 AND request IS NULL AND from_request IS NULL") != 1 || count(t, db, "SELECT COUNT(*) FROM tasks WHERE title='second' AND request=id AND from_request=7") != 1 {
		t.Fatal("the first task kept the request or the second did not take the message")
	}
}

func TestMessageCommandsFindTheTaskOpenedFromItsTurn(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request, own_part) VALUES(10, 'first', 'worker', 'manager', 12, 10, 7, 'open')")
	result := call(t, mk("manager"),
		requestLine("task.request", 1, `"request":7,`, "request"),
		requestLine("task.begin", 2, `"title":"again","message":7,`, "begin"))
	for _, reply := range result {
		if reply["error"] != nil {
			t.Fatalf("%v", reply)
		}
		value := reply["result"].(map[string]any)
		if value["task"] != float64(10) || value["existing"] != true {
			t.Errorf("expected existing task 10: %v", reply)
		}
	}
}

func TestPromotedFirstTaskStillWaitsForItsChild(t *testing.T) {
	database, mk := discardEnv(t)
	exec(t, database,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_at, queued_by, request, from_request, own_part, parent_task) VALUES(10, 'first', 'worker', 'manager', 12, 12, 'manager', 10, 7, 'done', NULL), (11, 'child', 'other', 'worker', 13, 13, 'worker', 10, NULL, NULL, 10)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(10,11,13)")
	open := `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, mk("manager", &fakeTeller{}), open); result[0]["error"] != nil {
		t.Fatalf("second: %v", result[0])
	}
	if waits, err := db.TaskWaits(database, 10); err != nil || !waits {
		t.Fatal("promotion removed the first task's wait")
	}
	done := `{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":11,"evidence":"finished","request_id":"finish"}}`
	teller := &fakeTeller{}
	if result := call(t, mk("other", teller), done); result[0]["error"] != nil {
		t.Fatalf("finish child: %v", result[0])
	}
	if waits, err := db.TaskWaits(database, 10); err != nil || waits || count(t, database, "SELECT COUNT(*) FROM tasks WHERE id=10 AND done_evidence IS NULL") != 1 {
		t.Fatalf("the first task did not return after its child finished: waits %v error %v", waits, err)
	}
	task, err := db.GetTask(database, 10)
	if err != nil {
		t.Fatal(err)
	}
	state, err := db.TaskState(database, task)
	if err != nil || state != "queued" || task.Owner != keyOf(database, "worker") {
		t.Fatalf("the first task did not return to its agent: state %q, error %v", state, err)
	}
}

func TestDiscardedFirstMessageTaskLetsNextTaskClaimMessage(t *testing.T) {
	database, mk := discardEnv(t)
	exec(t, database,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request, own_part, discarded_by, discarded_at) VALUES(10, 'discarded', 'worker', 'manager', 12, 10, 7, 'open', 'manager', 13)")
	line := `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, mk("manager", &fakeTeller{}), line); result[0]["error"] != nil {
		t.Fatalf("second: %v", result[0])
	}
	if count(t, database, "SELECT COUNT(*) FROM tasks WHERE id=10 AND from_request IS NULL") != 1 || count(t, database, "SELECT COUNT(*) FROM tasks WHERE title='second' AND request=id AND from_request=7") != 1 {
		t.Fatal("the new task did not claim the discarded task's message")
	}
}

func TestPromotedStoryReturnsOnceWhenItsLastWorkEnds(t *testing.T) {
	database, mk := discardEnv(t)
	exec(t, database,
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'work', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_at, queued_by, request, from_request, own_part) VALUES(10, 'first', 'worker', 'manager', 12, 12, 'manager', 10, 7, 'open')")
	open := `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"other","title":"second","body":"b","request_id":"second"}}`
	if result := call(t, mk("manager", &fakeTeller{}), open); result[0]["error"] != nil {
		t.Fatalf("second: %v", result[0])
	}
	var story, second int64
	if err := database.QueryRow("SELECT id FROM tasks WHERE from_request=7").Scan(&story); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow("SELECT id FROM tasks WHERE title='second'").Scan(&second); err != nil {
		t.Fatal(err)
	}
	finish := func(agent string, tid int64, key string, teller *fakeTeller) {
		t.Helper()
		line := fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":%d,"evidence":"finished","request_id":%q}}`, tid, key)
		if result := call(t, mk(agent, teller), line); result[0]["error"] != nil {
			t.Fatalf("finish %d: %v", tid, result[0])
		}
	}
	finish("worker", 10, "finish-first", &fakeTeller{})
	if waits, err := db.TaskWaits(database, story); err != nil || !waits {
		t.Fatal("story stopped waiting while its second task was open")
	}
	teller := &fakeTeller{}
	finish("other", second, "finish-second", teller)
	if waits, err := db.TaskWaits(database, story); err != nil || waits {
		t.Fatal("story did not stop waiting for its completed work")
	}
	if len(teller.edited) != 1 || fmt.Sprint(teller.edited[0].Freed) != "[manager]" {
		t.Fatalf("story did not return once to the message recipient: %+v", teller.edited)
	}
}
