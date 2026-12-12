package reads

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

// With two people, each reads their own chat with an agent and not the other's, in its page, its live events, chat.locate and both
// searches; what else the chat lists both read; the agent's transcript is its owner's only.
func TestEachPersonReadsOnlyTheirOwnChatWithAnAgent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	addAgent(t, e, "cat", "")
	bob, cat := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "cat")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', ?, ?, 1)", bob, cat)
	ins := func(id int, from, to, kind string) {
		run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES(?, ?, ?, ?, 'x', 'landed', ?)", id, id, from, to, kind)
	}
	ins(1, "p1", bob, "say") // the owner's word
	ins(2, "p2", bob, "say") // Kim's word
	ins(3, bob, "p2", "say") // its answer to Kim
	ins(4, bob, cat, "say")  // to another agent: shared
	ins(5, bob, "p1", "say") // its answer to the owner
	ins(6, cat, bob, "task") // another agent's task: shared
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 6)")
	owner, kim := asPerson("p1", "owner"), asPerson("p2", "member")
	want := map[*rpc.Conn]string{owner: "[1 4 5 6]", kim: "[2 3 4 6]"}
	name := map[*rpc.Conn]string{owner: "the owner", kim: "Kim"}
	boxWant := map[*rpc.Conn]string{owner: "[1 4 5]", kim: "[2 3 4]"} // the task's brief is the task's hit

	ids := func(got any) string {
		var out []int64
		for _, m := range got.(map[string]any)["messages"].([]any) {
			out = append(out, m.(map[string]any)["id"].(int64))
		}
		slices.Sort(out)
		return fmt.Sprint(out)
	}
	for c, w := range want {
		got, err := e.chatMessages(c, map[string]any{"agent": bob})
		if err != nil || ids(got) != w {
			t.Errorf("%s's page of bob's chat: %v %v, want %s", name[c], ids(got), err, w)
		}
		got, err = e.chatMessages(c, map[string]any{"agent": bob, "since": json.Number("0")})
		if err != nil || ids(got) != w {
			t.Errorf("%s's page after: %v %v, want %s", name[c], ids(got), err, w)
		}
		got, err = e.chatSearch(c, map[string]any{"agent": bob, "query": "x"})
		if err != nil || ids(got) != w {
			t.Errorf("%s's search of bob's chat: %v %v, want %s", name[c], ids(got), err, w)
		}
		got, err = e.chatSearch(c, map[string]any{"query": "x"})
		if err != nil || ids(got) != w {
			t.Errorf("%s's search of every chat: %v %v, want %s", name[c], ids(got), err, w)
		}
		hits, err := e.search(c, map[string]any{"query": "x"})
		var found []int64
		for _, h := range hits.(map[string]any)["hits"].([]any) {
			if h := h.(map[string]any); h["kind"] == "message" {
				found = append(found, h["request"].(int64))
			}
		}
		slices.Sort(found)
		if w := boxWant[c]; err != nil || fmt.Sprint(found) != w {
			t.Errorf("%s's search box: %v %v, want %s", name[c], found, err, w)
		}
	}

	run(t, e, "INSERT INTO session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, ?, 3, 's1', 'launch', 0, '', '')", bob)
	got, err := e.chatLocate(kim, map[string]any{"request": json.Number("3")})
	if err != nil || ids(got) != "[2 3 4 6]" || len(got.(map[string]any)["transcript"].([]any)) != 0 {
		t.Errorf("Kim locates her answer: %v %v, with no transcript", got, err)
	}
	got, err = e.chatLocate(owner, map[string]any{"request": json.Number("5")})
	if err != nil || len(got.(map[string]any)["transcript"].([]any)) == 0 {
		t.Errorf("the owner locates bob's answer with its transcript: %v %v", got, err)
	}
	if _, err := e.chatLocate(owner, map[string]any{"request": json.Number("2")}); err == nil {
		t.Error("the owner located Kim's word")
	}

	event := func(typ string, id int) *stream.Event {
		return &stream.Event{Topic: "chat", Type: typ, Agent: &bob, Data: json.RawMessage(fmt.Sprintf(`{"id": %d}`, id))}
	}
	inbox := func(id int) *stream.Event {
		return &stream.Event{Topic: "inbox", Type: "inbox.added", Agent: &bob, Data: json.RawMessage(fmt.Sprintf(`{"id": %d}`, id))}
	}
	for _, c := range []struct {
		person string
		ev     *stream.Event
		hidden bool
	}{
		{"p1", event("chat.message", 2), true}, {"p2", event("chat.message", 2), false},
		{"p1", event("chat.message", 1), false}, {"p2", event("chat.message", 1), true},
		{"p1", event("chat.message_removed", 3), true}, {"p2", event("chat.message", 4), false},
		{"p1", event("chat.message", 4), false}, {"p2", event("chat.message", 6), false},
		{"p1", event("chat.transcript", 0), false}, {"p2", event("chat.transcript", 0), true},
		{"p2", event("chat.working", 0), false},
		{"p1", inbox(2), true}, {"p2", inbox(2), false}, // Kim's word in bob's inbox
		{"p1", inbox(3), true}, {"p2", inbox(3), false}, // an item of Kim's own inbox
		{"p1", inbox(5), false}, {"p2", inbox(5), true}, // an item of the owner's
		{"p2", inbox(6), false}, // another agent's task to bob: shared
	} {
		if got := e.EventHidden(c.person, c.ev); got != c.hidden {
			t.Errorf("%s %s %s: hidden %v", c.person, c.ev.Type, c.ev.Data, got)
		}
	}

	if _, err := e.chatTranscript(owner, map[string]any{"agent": bob}); err != nil {
		t.Errorf("the owner reads bob's transcript: %v", err)
	}
	for _, read := range []func() (any, error){
		func() (any, error) { return e.chatTranscript(kim, map[string]any{"agent": bob}) },
		func() (any, error) { return e.chatStep(kim, map[string]any{"agent": bob, "item": json.Number("1")}) },
	} {
		var refused *rpc.Error
		if _, err := read(); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
			t.Errorf("Kim read bob's session: %v", err)
		}
	}

	got, err = e.chatSearch(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Key: bob}}, map[string]any{"query": "x"})
	if err != nil || ids(got) != "[1 2 3 4 5 6]" {
		t.Errorf("bob's own search: %v %v", ids(got), err)
	}
}
