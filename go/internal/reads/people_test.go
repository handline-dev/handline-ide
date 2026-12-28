package reads

import (
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

func asPerson(key, role string) *rpc.Conn {
	return &rpc.Conn{Caller: rpc.Caller{Role: role, Kind: "person", Key: key, Info: map[string]any{"kind": "person", "key": key}}}
}

// Each person's inbox holds what was sent to them, and their decisions are their own; a member lists only their own inbox, an owner
// anyone's.
func TestEachPersonReadsTheirOwnInboxAndDecisions(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok, landed_at) VALUES"+
		"(1, 10, 'amy', 'p1', 'for the owner', 'landed', 'say', 1, 10), (2, 20, 'amy', 'p2', 'for mia', 'landed', 'say', 1, 20)")
	mia := asPerson("p2", "member")
	lines := func(c *rpc.Conn, whose string) []any {
		t.Helper()
		params := map[string]any{}
		if whose != "" {
			params["whose"] = whose
		}
		got := queueOf(t, e, c, params)
		return got["lines"].([]any)
	}
	if l := lines(mia, ""); len(l) != 1 || l[0].(map[string]any)["line"] != "for mia" {
		t.Fatalf("mia's inbox: %v", l)
	}
	if l := lines(asFounder, ""); len(l) != 1 || l[0].(map[string]any)["line"] != "for the owner" {
		t.Fatalf("the owner's inbox: %v", l)
	}
	if l := lines(asFounder, "p2"); len(l) != 1 || l[0].(map[string]any)["line"] != "for mia" {
		t.Fatalf("an owner lists mia's: %v", l)
	}
	if _, err := e.inboxQueue(mia, map[string]any{"whose": "p1"}); err == nil {
		t.Fatal("a member listed the owner's inbox")
	}

	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence, done_at) VALUES(1, 'mia decides', 'amy', 'p2', 1, 'A', 30), "+
		"(2, 'the owner decides', 'amy', 'p1', 1, 'B', 30)")
	run(t, e, `INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p2', 'A', 25), (2, 2, 'p1', 'B', 25)`)
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(25, 'p2', 'task_turn_pop', '{"task_id": 1, "agent": "p2", "comment": 1}'), `+
		`(25, 'p1', 'task_turn_pop', '{"task_id": 2, "agent": "p1", "comment": 2}')`)
	for who, want := range map[string]int64{"p2": 1, "p1": 2} {
		got, err := e.For(who).decidedNew(40)
		if err != nil || len(got) != 1 || !got[want] {
			t.Errorf("%s decided %v %v, want T%d", who, got, err, want)
		}
	}
}
