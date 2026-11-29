package reads

import "testing"

func TestAFoundersChatMessageSaysWhatBecameOfIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO requests(id, ref, ts, requester, target, body, state, kind, edge_ok, landed_at) VALUES"+
		"(1, 'aaaaaaaaaaa1', 10, 'p1', 'lead', 'make it', 'landed', 'say', 1, 10), (2, 'aaaaaaaaaaa2', 20, 'p1', 'lead', 'thanks', 'landed', 'say', 1, 20), "+
		"(3, 'aaaaaaaaaaa3', 30, 'lead', 'p1', 'done', 'landed', 'say', 1, 30)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(5, 'made', 'lead', 'p1', 1, 1)")
	pass := e.ChatRequests()
	for id, want := range map[int64]any{1: int64(5), 2: nil} {
		req, err := pass.Get(id)
		if err != nil || req == nil {
			t.Fatalf("%d: %v", id, err)
		}
		if req.Message["request_task"] != want {
			t.Errorf("%d: %v", id, req.Message["request_task"])
		}
	}
	req, _ := pass.Get(3)
	if _, has := req.Message["request_task"]; has {
		t.Errorf("an agent's message does not carry it")
	}
}
