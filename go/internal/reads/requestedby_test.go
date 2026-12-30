package reads

import (
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// A request says which person it is from, on a board two people share: who opened it or whom it answers to, else whose message an agent
// opened it from, else who sent a message linked to it. asker stays who the task answers to.
func TestTasksListSaysWhichPersonARequestIsFrom(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES"+
		"(1, 1, 'p1', 'amy', 'b', 'landed', 'say', 1), (2, 2, 'p2', 'amy', 'b', 'landed', 'say', 1), (3, 3, 'sys', 'amy', 'b', 'landed', 'say', 1), (4, 4, 'p1', 'amy', 'b', 'landed', 'say', 1), (5, 5, 'sys', 'amy', 'b', 'landed', 'say', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, reporter, created_at, request, from_request) VALUES"+
		"(1, 'p1 opened it', 'bob', 'p1', NULL, 1, 1, NULL), "+
		"(2, 'p2 opened it', 'bob', 'p2', NULL, 1, 2, NULL), "+
		"(3, 'it answers to p2', 'bob', 'amy', 'p2', 1, 3, 4), "+
		"(4, 'from the message of p1', 'bob', 'amy', NULL, 1, 4, 1), "+
		"(5, 'from the message of p2, one of p1 linked', 'bob', 'amy', 'amy', 1, 5, 2), "+
		"(6, 'a message of p2 linked', 'bob', 'amy', NULL, 1, 6, 3), "+
		"(7, 'no person', 'bob', 'amy', NULL, 1, 7, 5), "+
		"(8, 'under a request', 'bob', 'p1', NULL, 1, 1, NULL), "+
		"(9, 'own work', 'bob', 'amy', NULL, 1, NULL, NULL), "+
		"(10, 'p1 opened it, it answers to p2', 'bob', 'p1', 'p2', 1, 10, NULL)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(5, 1), (6, 2), (9, 1)")
	list, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][2]any{1: {"p1", "p1"}, 2: {"p2", "p2"}, 3: {"p2", "p2"}, 4: {"p1", "amy"}, 5: {"p2", "amy"}, 6: {"p2", "p2"}, 7: {nil, "amy"},
		8: {nil, "p1"}, 9: {nil, "p1"}, 10: {"p2", "p2"}}
	items := list.(map[string]any)["items"].([]any)
	if len(items) != len(want) {
		t.Fatalf("listed %d tasks, want %d", len(items), len(want))
	}
	for _, it := range items {
		m := it.(map[string]any)
		if got := [2]any{m["requested_by"], m["asker"]}; got != want[m["id"].(int64)] {
			t.Errorf("T%d %s: requested_by and asker %v, want %v", m["id"], m["title"], got, want[m["id"].(int64)])
		}
	}
}
