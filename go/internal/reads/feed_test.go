package reads

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAnAgentIsSentOnlyWhatItsOwnReadsWouldReturn(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	addAgent(t, e, "other", "")
	for _, q := range []string{
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'notifications', 'prompt_asked', 'other', '{"command":"rm -rf /secret"}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'notifications', 'stall', 'worker', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'notifications', 'something_new', 'worker', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'inbox', 'inbox.added', 'other', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'inbox', 'inbox.added', 'worker', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'tasks', 'task.changed', 'other', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'tasks', 'task.changed', 'worker', '{}')`,
		`INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'proposals', 'proposal.changed', NULL, '{}')`,
	} {
		if _, err := e.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	feed := func(c *rpc.Conn) (events []map[string]any, cursor float64) {
		got, err := e.eventsFeed(c, map[string]any{"topics": []any{"notifications", "inbox", "tasks", "proposals"}, "since": json.Number("0")})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(got)
		var out struct {
			Events []map[string]any
			Cursor float64
		}
		json.Unmarshal(b, &out)
		return out.Events, out.Cursor
	}
	agent := &rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: "worker", Info: map[string]any{"kind": "agent", "name": "worker"}}}
	got, cursor := feed(agent)
	var seen []string
	for _, ev := range got {
		seen = append(seen, ev["topic"].(string)+" "+ev["type"].(string))
	}
	if want := "notifications stall,inbox inbox.added,tasks task.changed,proposals proposal.changed"; strings.Join(seen, ",") != want {
		t.Fatalf("%v", seen)
	}
	member := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Info: map[string]any{"kind": "person"}}}
	all, top := feed(member)
	if len(all) != 8 || cursor != top {
		t.Fatalf("a member gets all %d, and the cursor is where the log was read to (%v, %v)", len(all), cursor, top)
	}
}

// A person polls what a subscription would send them: neither another person's chat with an agent nor their personal items, and the
// cursor is still where the log was read to.
func TestAPersonPollsOnlyWhatTheirSubscriptionWouldSend(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(1, 1, 'p1', ?, 'private words', 'landed', 'say')", bob)
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(2, 2, ?, 'p1', 'private reply', 'landed', 'say')", bob)
	run(t, e, "INSERT INTO session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, ?, 3, 's1', 'launch', 0, '', '')", bob)
	for _, ev := range [][]any{
		{"chat", "chat.line", bob, `{"message": {"id": 1, "body": "private words"}}`},
		{"chat", "chat.line", bob, `{"message": {"id": 2, "body": "private reply"}}`},
		{"chat", "chat.message", bob, `{"id": 2}`},
		{"chat", "chat.transcript", bob, `{"id": 0}`},
		{"for_you", "for_you.changed", "p1", `{}`},
	} {
		run(t, e, "INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, ?, ?, ?, ?)", ev...)
	}
	feed := func(c *rpc.Conn, since any) (types []string, cursor any) {
		p := map[string]any{"topics": []any{"chat", "for_you"}}
		if since != nil {
			p["since"] = since
		}
		got, err := e.eventsFeed(c, p)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range got.(map[string]any)["events"].([]any) {
			types = append(types, ev.(map[string]any)["type"].(string))
		}
		return types, got.(map[string]any)["cursor"]
	}
	for _, since := range []any{nil, json.Number("0")} {
		if got, cursor := feed(asPerson("p1", "owner"), since); len(got) != 5 || cursor != int64(5) {
			t.Errorf("the owner polls their chat and items from %v: %v, cursor %v", since, got, cursor)
		}
		if got, cursor := feed(asPerson("p2", "member"), since); len(got) != 0 || cursor != int64(5) {
			t.Errorf("Kim polls nothing of the owner's from %v, the cursor past it: %v, cursor %v", since, got, cursor)
		}
	}

	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(3, 3, ?, 'p2', 'for Kim', 'queued', 'ask')", bob)
	run(t, e, `INSERT INTO stream_log(ts, topic, type, agent, data) VALUES(1, 'agents', 'agent.changed', ?, '{"founder_unread":3}')`, bob)
	unread := func(c *rpc.Conn) any {
		got, err := e.eventsFeed(c, map[string]any{"topics": []any{"agents"}})
		if err != nil {
			t.Fatal(err)
		}
		events := got.(map[string]any)["events"].([]any)
		if len(events) != 1 {
			t.Fatalf("%v", events)
		}
		return events[0].(map[string]any)["data"].(map[string]any)["founder_unread"]
	}
	if got := unread(asPerson("p1", "owner")); got != json.Number("3") {
		t.Errorf("the owner's row as logged: %v", got)
	}
	if got := unread(asPerson("p2", "member")); got != json.Number("1") {
		t.Errorf("Kim's row carries her own unread: %v", got)
	}
}
