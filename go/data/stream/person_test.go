package stream

import "testing"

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
