package taskwrites

import (
	"fmt"
	"strings"
	"testing"
)

// Its opener sets or clears the founder request a task serves; a sub-task, another's task and a task that serves none as the target are
// refused, and tasks opened after a message say which request they took.
func TestTheOpenerSetsOrClearsTheRequestATaskServes(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task) VALUES"+
			"(1, 'the request', 'manager', 'p1', 1, 1, NULL), (2, 'mine', 'worker', 'manager', 1, NULL, NULL), (3, 'theirs', 'worker', 'gp', 1, NULL, NULL), "+
			"(4, 'child', 'worker', 'manager', 1, 1, 1), (5, 'plain', 'worker', 'manager', 1, NULL, NULL), "+
			"(6, 'top', 'worker', 'manager', 1, 1, NULL), (7, 'under top', 'worker', 'manager', 1, 1, 6)")
	srv := mk("manager", &fakeTeller{})
	n := 0
	edit := func(tid int, params string) string {
		n++
		r := call(t, srv, requestLine("task.edit", n, fmt.Sprintf(`"task":%d,%s`, tid, params), fmt.Sprintf("e%d", n)))[0]
		if why := refusalOf(r); why != "" {
			return why
		}
		return fmt.Sprint(r["result"].(map[string]any)["said"])
	}
	request := func(tid int) int {
		return count(t, db, "SELECT COALESCE(request, 0) FROM tasks WHERE id = ?", tid)
	}
	for _, c := range []struct {
		tid          int
		params, want string
		request      int
	}{
		{2, `"request":1,`, "serves the owner's request T1, not no owner request", 1},
		{2, `"request":4,`, "already serves the owner's request T1", 1},
		{2, `"no_request":true,`, "serves no owner request, not the owner's request T1", 0},
		{2, `"no_request":true,`, "already serves no owner request", 0},
		{2, `"request":5,`, "refused: T5 serves no owner request", 0},
		{2, `"request":9,`, "refused: there is no T9", 0},
		{2, `"request":1,"no_request":true,`, "bad_request: no_request and request together", 0},
		{3, `"request":1,`, "only its opener, the task's person or an owner", 0},
		{4, `"no_request":true,`, "serves its parent T1's request", 1},
		{6, `"no_request":true,`, "has sub-tasks", 1},
	} {
		if got := edit(c.tid, c.params); !strings.Contains(got, c.want) || request(c.tid) != c.request {
			t.Errorf("T%d %s: %q, request T%d; want %q, T%d", c.tid, c.params, got, request(c.tid), c.want, c.request)
		}
	}
	if count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND json_extract(payload, '$.task_id') = 2 AND json_extract(payload, '$.request.new') = 1") != 1 {
		t.Error("the request edit is kept in the task's history")
	}

	exec(t, db, "INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(7, 'p1', 'manager', 'fix it', 'landed', 'say', 2, 2, 1)")
	open := func(id int, title string) string {
		r := call(t, srv, requestLine("task.new", id, fmt.Sprintf(`"owner":"worker","title":%q,"body":"b",`, title), title))[0]
		return fmt.Sprint(r["result"].(map[string]any)["said"])
	}
	if first := open(20, "first"); !strings.Contains(first, "it is an owner's request") || !strings.Contains(first, "--no-parent") {
		t.Errorf("the first task after the message: %q", first)
	}
	if second := open(21, "second"); !strings.Contains(second, "serves the owner's request") || !strings.Contains(second, "--no-parent") {
		t.Errorf("the second task should name its story: %q", second)
	}
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request) VALUES(30, 'held', 'manager', 'p1', 1, 30, 9)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('manager', 'idle', 30, 1)",
		"INSERT INTO events(ts, agent, kind) VALUES(3, 'manager', 'Stop')")
	r := call(t, srv, requestLine("task.new", 22, `"owner":"worker","title":"under held","body":"b",`, "under held"))[0]
	if said := fmt.Sprint(r["result"].(map[string]any)["said"]); strings.Contains(said, "request") || count(t, db, "SELECT COUNT(*) FROM tasks WHERE title = 'under held' AND parent_task = 30") != 1 {
		t.Errorf("a task under the held request says no request line: %q", said)
	}
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(40, 'old request', 'manager', 'p1', 1, 40), (41, 'beside old request', 'worker', 'manager', 1, 40)")
	if got := edit(41, `"no_parent":true,`); !strings.Contains(got, "serves no owner request") || request(41) != 0 {
		t.Errorf("taking root work out of an old request: %q", got)
	}
}
