package screenpipe

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// A person's hold goes back to the agent once they send no input for the agent's idle time, which input restarts; 0 keeps it.
func TestAHoldWithNoInputForItsIdleTimeGoesBack(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	now := time.Unix(1000, 0)
	idle := 30 * time.Second
	var waits []time.Duration
	var fire []func()
	w.hub.Now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	w.hub.IdleGiveBack = func(string) time.Duration { mu.Lock(); defer mu.Unlock(); return idle }
	w.hub.After = func(d time.Duration, f func()) func() {
		mu.Lock()
		defer mu.Unlock()
		waits, fire = append(waits, d), append(fire, f)
		return func() {}
	}
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
	last := func() func() { mu.Lock(); defer mu.Unlock(); return fire[len(fire)-1] }
	held := func() bool { return w.hub.holder(key{"a1", "browser"})["kind"] == "person" }
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.take", page+req()))
	advance(20 * time.Second)
	result(t, c.call("screen.input", page+`,"event":{"kind":"text","text":"x"}`+req()))
	advance(10 * time.Second)
	last()()
	if !held() {
		t.Fatal("given back 10 s after an input")
	}
	mu.Lock()
	if got := waits[len(waits)-1]; got != 20*time.Second {
		t.Errorf("the rest waited %s", got)
	}
	idle = 0
	mu.Unlock()
	advance(time.Hour)
	last()()
	if !held() {
		t.Fatal("given back with the idle time 0")
	}
	mu.Lock()
	idle = 30 * time.Second
	mu.Unlock()
	result(t, c.call("screen.give_back", page+req()))
	result(t, c.call("screen.take", page+req()))
	advance(30 * time.Second)
	last()()
	if held() {
		t.Fatal("still held after 30 s with no input")
	}
	if c.notice("screen_holder", 3)["holder"].(map[string]any)["kind"] != "agent" {
		t.Error("watchers were not told it went back")
	}
	if _, _, released := w.src.counts(); released != 2 {
		t.Errorf("released %d times: the idle give back clears what was typed", released)
	}
}

// A chat message from the holder gives the agent its screens back, the one held by person and the one held by name; one from someone
// else does not.
func TestAChatMessageFromTheHolderGivesTheScreensBack(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	w.hub.HoldTab("a1", name)
	w.hub.mu.Lock()
	person := w.hub.holds[key{"a1", "browser"}].person
	w.hub.mu.Unlock()
	w.hub.Spoke("a1", "someone", "someone else")
	if w.hub.holder(key{"a1", "browser"})["kind"] != "person" {
		t.Fatal("another's message gave it back")
	}
	w.hub.Spoke("a1", person, name)
	w.hub.mu.Lock()
	left := len(w.hub.holds)
	w.hub.mu.Unlock()
	if left != 0 {
		t.Errorf("%d holds left after the holder's message", left)
	}
	var none *Hub
	none.Spoke("a1", person, name)
}

// A device's button or turn is refused on a page.
func TestAButtonOnAPageIsRefused(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.take", page+req()))
	for _, ev := range []string{`{"kind":"button","name":"home"}`, `{"kind":"rotate","to":"left"}`} {
		if got := refusal(c.call("screen.input", page+`,"event":`+ev+req())); got != "a page has no buttons to press or turn" {
			t.Errorf("%s on a page: %q", ev, got)
		}
	}
	for _, ev := range []string{`{"kind":"button","name":"power"}`, `{"kind":"rotate","to":"up"}`} {
		if got := refusal(c.call("screen.input", page+`,"event":`+ev+req())); !strings.Contains(got, "a ") {
			t.Errorf("%s was taken: %q", ev, got)
		}
	}
	if ev, err := ParseInput(map[string]any{"kind": "button", "name": "back"}); err != nil || ev.Wire()["name"] != "back" {
		t.Errorf("a back button: %+v %v", ev, err)
	}
}
