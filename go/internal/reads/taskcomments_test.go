package reads

import (
	"encoding/json"
	"fmt"
	"testing"
)

func nums(p map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range p {
		out[k] = json.Number(fmt.Sprint(v))
	}
	return out
}

func TestAFounderCommentShowsWhereItsTellStandsForEachReader(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p1', 'hi', 1), (2, 1, 'amy', 'mine', 2)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, landed_at, delivered_at, read_at) VALUES"+
		"(1, 1, 'n', 'a', 'b', 'landed', 'say', 2, 100, NULL, NULL),"+ // held for a digest
		"(2, 1, 'n', 'b', 'b', 'landed', 'say', 2, 100, 200, NULL),"+ // sent in a digest
		"(3, 1, 'n', 'c', 'b', 'landed', 'say', 2, 100, 200, 300),"+ // opened
		"(4, 1, 'n', 'd', 'b', 'landed', 'say', 0, 400, NULL, NULL),"+ // typed at once
		"(5, 1, 'p1', 'e', 'T1 is your turn again', 'withdrawn', 'task', 0, NULL, NULL, NULL)") // a return withdrawn before it reached e
	run(t, e, "INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(1, 'a', 1), (1, 'b', 2), (1, 'c', 3), (1, 'd', 4), (1, 'e', 5), (2, 'a', 1)")
	got, err := e.taskGet(nil, nums(map[string]any{"task": 1}))
	if err != nil {
		t.Fatal(err)
	}
	comments := got.(map[string]any)["comments"].([]any)
	var states []string
	for _, r := range comments[0].(map[string]any)["readers"].([]any) {
		states = append(states, r.(map[string]any)["agent"].(string)+":"+r.(map[string]any)["state"].(string))
	}
	if fmt.Sprint(states) != "[a:held b:sent c:read d:read]" {
		t.Fatalf("%v", states)
	}
	if m, ok := comments[0].(map[string]any)["readers"].([]any)[0].(map[string]any)["minutes"]; !ok || m != 1 {
		t.Fatalf("a held reader says how long until its digest: %v", comments[0])
	}
	if _, ok := comments[1].(map[string]any)["readers"]; ok {
		t.Fatal("only the founder's comments show readers")
	}
}

// A founder's comment shows whom it went to: a tell sent on by a later move of the task from one that reached its reader is left out, and
// one sent on from a tell that never reached its reader shows in its place.
func TestAFounderCommentsReadersLeaveOutTheTellsALaterMoveSentOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p1', 'hi', 1), (2, 1, 'p1', 'later', 2)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, landed_at) VALUES"+
		"(1, 1, 'p1', 'a', 'b', 'landed', 'task', 0, 100),"+ // reached a
		"(2, 1, 'p1', 'b', 'b', 'landed', 'task', 0, 100),"+ // sent on from 1: b is not whom it went to
		"(3, 1, 'p1', 'c', 'b', 'landed', 'task', 0, 100),"+ // sent on from 2: neither is c
		"(4, 1, 'p1', 'd', 'b', 'withdrawn', 'task', 0, NULL),"+ // moved before it reached d
		"(5, 1, 'p1', 'e', 'b', 'landed', 'task', 0, 100)") // sent on from 4: the comment went to e
	run(t, e, "INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(1, 'a', 1), (1, 'b', 2), (1, 'c', 3), (2, 'd', 4), (2, 'e', 5)")
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES"+
		`(1, '', 'task_forward', '{"task_id":1,"request_id":2,"carries":"resend","from":1}'),`+
		`(1, '', 'task_forward', '{"task_id":1,"request_id":3,"carries":"resend","from":2}'),`+
		`(1, '', 'task_forward', '{"task_id":1,"request_id":5,"carries":"resend","from":4}')`)
	got, err := e.taskGet(nil, nums(map[string]any{"task": 1}))
	if err != nil {
		t.Fatal(err)
	}
	var who []string
	for _, c := range got.(map[string]any)["comments"].([]any) {
		for _, r := range c.(map[string]any)["readers"].([]any) {
			who = append(who, r.(map[string]any)["agent"].(string))
		}
		who = append(who, "|")
	}
	if fmt.Sprint(who) != "[a | e |]" {
		t.Fatalf("%v", who)
	}
}
