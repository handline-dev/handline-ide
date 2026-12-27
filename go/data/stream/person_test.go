package stream

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// A personal topic's event of a person (its Agent a person key) goes to that person's subscriptions only, whatever agent they filter
// on; an event of no one goes to all, and a tasks event of a person to everyone.
func TestAPersonsEventGoesToThatPersonOnly(t *testing.T) {
	kim, owner, bob := "p2", "p1", "a3"
	ev := func(agent *string) *Event { return &Event{Topic: "for_you", Agent: agent} }
	subOf := func(person, agent string) *sub {
		return &sub{topics: map[string]bool{"for_you": true, "tasks": true, "proposals": true}, person: person, agent: agent}
	}
	for _, c := range []struct {
		s    *sub
		e    *Event
		want bool
	}{
		{subOf("p2", ""), ev(&kim), true},
		{subOf("p1", ""), ev(&kim), false},
		{subOf("", ""), ev(&kim), false},
		{subOf("p2", "a3"), ev(&kim), true},
		{subOf("p1", ""), ev(&owner), true},
		{subOf("p1", ""), ev(nil), true},
		{subOf("p1", "a4"), ev(&bob), false},
		{subOf("p1", ""), &Event{Topic: "tasks", Agent: &kim}, true}, // a task waiting on Kim is still on everyone's board
		{subOf("p2", ""), &Event{Topic: "proposals", Agent: &kim}, true},
		{subOf("p1", ""), &Event{Topic: "proposals", Agent: &kim}, false},
		{subOf("", ""), &Event{Topic: "proposals", Agent: &kim}, false},
		{subOf("p1", ""), &Event{Topic: "proposals", Agent: &bob}, true},
	} {
		if got := c.s.wants(c.e); got != c.want {
			t.Errorf("person %q agent %q, event of %v: %v", c.s.person, c.s.agent, c.e.Agent, got)
		}
	}
}

// An event the hub hides from a person (Hub.Hides) is not sent to their subscription; the rest is.
func TestAnEventHiddenFromAPersonIsNotSentToThem(t *testing.T) {
	bob := "a3"
	s := &sub{topics: map[string]bool{"chat": true}, person: "p2"}
	s.hides = func(ev *Event) bool { return ev.Type == "chat.line_removed" }
	if s.wants(&Event{Topic: "chat", Type: "chat.line_removed", Agent: &bob}) {
		t.Error("a hidden event was sent")
	}
	if !s.wants(&Event{Topic: "chat", Type: "chat.line", Agent: &bob}) {
		t.Error("an event not hidden was kept back")
	}
}

// A subscription to one agent's events takes those of its person's seat of it (Hub.Shown) and no other agent's.
func TestASubscriptionToAnAgentTakesThePersonsSeatOfIt(t *testing.T) {
	bob, kims, cat := "a3", "a7", "a4"
	s := &sub{topics: map[string]bool{"chat": true}, person: "p2", agent: bob}
	s.shown = func(agent string) string {
		if agent == kims {
			return bob
		}
		return agent
	}
	for agent, want := range map[string]bool{bob: true, kims: true, cat: false} {
		if got := s.wants(&Event{Topic: "chat", Type: "chat.line", Agent: &agent}); got != want {
			t.Errorf("an event of %s: %v", agent, got)
		}
	}
}

// A logged event is rendered once per person, however many of their connections it is offered to; a live-only one each time.
func TestAPersonsConnectionsShareOneRenderOfAnEvent(t *testing.T) {
	h := NewHub()
	calls := 0
	h.Render = func(string, *Event) *Event { calls++; return nil }
	ev := &Event{Topic: "tasks", Cursor: 7}
	h.renderFor("p2", ev)
	h.renderFor("p2", ev)
	h.renderFor("p3", ev)
	h.renderFor("p2", &Event{Topic: "tasks", Cursor: 8})
	live := &Event{Topic: "tasks"}
	h.renderFor("p2", live)
	h.renderFor("p2", live)
	if calls != 5 {
		t.Fatalf("%d renders, want 5", calls)
	}
}

// A member's devices subscription is sent only the events of devices of their own person; an owner's is sent them all.
func TestAMembersDevicesFeedIsTheirOwnPersonsDevices(t *testing.T) {
	own := &Event{Topic: devicesTopic, Type: "device.changed", Data: json.RawMessage(`{"id":"d1","person":"p2"}`)}
	other := &Event{Topic: devicesTopic, Type: "device.changed", Data: json.RawMessage(`{"id":"d2","person":"p1"}`)}
	none := &Event{Topic: devicesTopic, Type: "device.revoked", Data: json.RawMessage(`{"device":"d3","person":null}`)}
	member := &sub{topics: map[string]bool{devicesTopic: true, "accounts": true}, person: "p2", ownOnly: true}
	owner := &sub{topics: map[string]bool{devicesTopic: true}, person: "p1"}
	for _, c := range []struct {
		s    *sub
		e    *Event
		want bool
	}{{member, own, true}, {member, other, false}, {member, none, false}, {owner, own, true}, {owner, other, true}} {
		if got := c.s.wants(c.e); got != c.want {
			t.Errorf("person %q, event %s: %v", c.s.person, c.e.Data, got)
		}
	}
}

// A refused topic names itself, and an agent is refused the devices topic, so a client drops only that one.
func TestARefusedTopicNamesItself(t *testing.T) {
	agent := &rpc.Conn{Caller: rpc.Caller{Kind: "agent", Role: "agent"}}
	err := Allowed(agent, "accounts", devicesTopic)
	var e *rpc.Error
	if !errors.As(err, &e) || e.Data["topic"] != devicesTopic {
		t.Fatalf("%v", err)
	}
	member := &rpc.Conn{Caller: rpc.Caller{Kind: "device", Role: "member"}}
	if err := Allowed(member, "accounts", devicesTopic); err != nil {
		t.Fatal(err)
	}
	if _, err := check(map[string]any{"topics": []any{"nope"}}); !errors.As(err, &e) || e.Data["topic"] != "nope" {
		t.Fatalf("%v", err)
	}
}
