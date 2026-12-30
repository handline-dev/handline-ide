package reads

import (
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
)

func endedOf(v map[string]any) string {
	var out []string
	for _, r := range v["ended"].([]map[string]any) {
		out = append(out, fmt.Sprintf("T%v:%v:%v:%v", r["task"], r["state"], r["by"], r["line"]))
	}
	return fmt.Sprint(out)
}

func decidedRequests(v map[string]any) string {
	var out []string
	for _, d := range v["decided"].([]map[string]any) {
		if d["kind"] == "request" {
			out = append(out, fmt.Sprintf("T%v", d["request"].(map[string]any)["task"]))
		}
	}
	return fmt.Sprint(out)
}

// A request of the founder's that nobody decided on counts as new when its whole tree has ended, at the last end, until they open its root or the
// task that ended last; then it is a decision by when it ended. A root done with a task handed on is open until that task ends.
func TestAnEndedRequestIsNewUntilSeen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'p1', 'bob', 'do it', 'landed', 'say', 1), (2, 2, 'p1', 'bob', 'also do it', 'landed', 'say', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request, done_evidence, done_at) VALUES(1, 'from a message', 'bob', 'bob', 10, 1, 1, 'shipped', ?), (2, 'handed on', 'bob', 'bob', 10, 2, 2, 'handed to amy as T3', ?), (5, 'lone', 'bob', 'bob', 10, 5, NULL, 'did', ?)", now-300, now-200, now-100)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, parent_task) VALUES(3, 'the child', 'a2', 'bob', 10, 'bob', 2, 2)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(4, 'asked', 'bob', 'bob', 10, 4)")
	run(t, e, "UPDATE tasks SET done_evidence = 'asked and answered', done_at = ? WHERE id = 4", now-50)
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(5, 'p1', 'task_turn_pop', '{"task_id": 4, "agent": "p1", "to": "bob", "comment": 9}')`)

	v := requestsViewOf(t, e, nil)
	if got := endedOf(v); got != "[T4:done:bob:asked and answered T5:done:bob:did T1:done:bob:shipped]" {
		t.Fatalf("T2 waits for its child and T4 has an unseen result: %s", got)
	}
	if n := v["counts"].(map[string]any)["new"]; n != 3 {
		t.Fatalf("three ended requests are new: %v", n)
	}

	run(t, e, "UPDATE tasks SET discarded_by = 'amy', discard_reason = 'not needed', discarded_at = ? WHERE id = 3", now-10)
	if got := endedOf(requestsViewOf(t, e, nil)); got != "[T2:done:amy:not needed T4:done:bob:asked and answered T5:done:bob:did T1:done:bob:shipped]" {
		t.Fatalf("the child ended last, the root is done: %s", got)
	}

	if err := db.SetCursor(e.DB, db.ResultSeenKey("p1", 3), now); err != nil { // the task that ended last
		t.Fatal(err)
	}
	if err := db.SetCursor(e.DB, db.ResultSeenKey("p1", 5), now); err != nil { // the root
		t.Fatal(err)
	}
	v = requestsViewOf(t, e, nil)
	if got := endedOf(v); got != "[T4:done:bob:asked and answered T1:done:bob:shipped]" {
		t.Fatalf("seen through the last task and through the root: %s", got)
	}
	if got := decidedRequests(v); got != "[T2 T5]" {
		t.Fatalf("what was seen joins the decisions by when it ended: %s", got)
	}
}
