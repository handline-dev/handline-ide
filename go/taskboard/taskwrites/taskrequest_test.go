package taskwrites

import (
	"fmt"
	"strings"
	"testing"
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
		// a founder's top message in manager's turn, which the turn rule would make the task's own request (and its turn_origin)
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(60, 'p1', 'manager', 'm', 'landed', 'say', 1, 1, 1)")
	ok(call(t, mk("manager", &fakeTeller{}), newTask(2, "relayed", `,"request":`+fmt.Sprint(idOf("serves 3")))))
	check("relayed", 3)
	var relayedParent, relayedOrigin any
	db.QueryRow("SELECT parent_task, turn_origin FROM tasks WHERE title = 'relayed'").Scan(&relayedParent, &relayedOrigin)
	if relayedParent != nil || relayedOrigin != nil {
		t.Errorf("relayed hangs under the held request or claims the turn's message: parent %v turn_origin %v", relayedParent, relayedOrigin)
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
		var req, origin, from, parent any
		db.QueryRow("SELECT request, turn_origin, from_request, parent_task FROM tasks WHERE title = ?", title).Scan(&req, &origin, &from, &parent)
		return fmt.Sprint(req, origin, from, parent)
	}
	for _, c := range []struct{ agent, title string }{{"manager", "first"}, {"manager", "second"}, {"other", "held gives none"}, {"gp", "already a task"}} {
		if r := call(t, mk(c.agent, &fakeTeller{}), newTask(2, c.title)); r[0]["error"] != nil {
			t.Fatalf("%v", r[0])
		}
	}
	var first, held int64
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'first'").Scan(&first)
	_ = qrow(db, "SELECT id FROM tasks WHERE title = 'held gives none'").Scan(&held)
	for title, want := range map[string]string{
		"first":           fmt.Sprintf("%d 7 <nil> <nil>", first), // a root, from 7 by turn_origin; from_request untouched
		"second":          "<nil> <nil> <nil> <nil>",              // only the first task opened after the message takes it
		"held gives none": fmt.Sprintf("%d 8 <nil> <nil>", held),  // its turn's message 8, not held T3's request
		"already a task":  "4 <nil> <nil> <nil>",
	} {
		if got := row(title); got != want {
			t.Errorf("%s: request turn_origin from_request parent = %s, want %s", title, got, want)
		}
	}

	// A reply in 7's thread, in manager's next turn, joins 7's request; a reply in a thread nothing holds is no request.
	exec(t, db, "UPDATE tasks SET created_at = 12 WHERE opened_by = 'manager'", "INSERT INTO events(ts, agent, kind) VALUES(20, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) VALUES"+
			"(101, 'manager', 'p1', 'plan?', 'landed', 'say', 21, 21, 0, 7), (102, 'p1', 'manager', 'yes, go ahead', 'landed', 'say', 22, 22, 1, 101)")
	if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "reply")); r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	if got, want := row("reply"), fmt.Sprintf("%d <nil> <nil> <nil>", first); got != want {
		t.Errorf("reply: %s, want %s", got, want)
	}
	exec(t, db, "UPDATE tasks SET created_at = 23 WHERE title = 'reply'", "INSERT INTO events(ts, agent, kind) VALUES(30, 'manager', 'Stop')",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) VALUES"+
			"(200, 'p1', 'manager', 'about 5', 'landed', 'say', 31, 31, 1, 5)")
	if r := call(t, mk("manager", &fakeTeller{}), newTask(2, "loose reply")); r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	if got := row("loose reply"); got != "<nil> <nil> <nil> <nil>" {
		t.Errorf("loose reply: %s", got)
	}
}
