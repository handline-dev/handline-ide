package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

func TestAFoundersChatMessageSaysWhatBecameOfIt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "lead", "")
	lead := teamtest.Key(t, e.Home, "lead")
	run(t, e, "INSERT INTO requests(id, ref, ts, requester, target, body, state, kind, edge_ok, landed_at) VALUES"+
		"(1, 'aaaaaaaaaaa1', 10, 'p1', '"+lead+"', 'make it', 'landed', 'say', 1, 10), (2, 'aaaaaaaaaaa2', 20, 'p1', '"+lead+"', 'thanks', 'landed', 'say', 1, 20), "+
		"(3, 'aaaaaaaaaaa3', 30, '"+lead+"', 'p1', 'done', 'landed', 'say', 1, 30)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(5, 'made', '"+lead+"', 'p1', 1, 1)")
	messages, _ := chatOf(t, e, lead)
	byID := map[int64]map[string]any{}
	for _, m := range messages {
		byID[m["id"].(int64)] = m
	}
	for id, want := range map[int64]any{1: int64(5), 2: nil} {
		if got := byID[id]; got == nil || got["request_task"] != want {
			t.Errorf("%d: %v", id, got)
		}
	}
	if _, has := byID[3]["request_task"]; has || byID[3] == nil {
		t.Errorf("an agent's message does not carry it")
	}
}
