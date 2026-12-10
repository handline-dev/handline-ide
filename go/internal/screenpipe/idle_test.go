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
	w.src.mu.Lock()
	w.src.typedPw = true
	w.src.mu.Unlock()
	advance(30 * time.Second)
	last()()
	if !held() {
		t.Fatal("given back while a typed password waits to be submitted")
	}
	w.src.mu.Lock()
	w.src.typedPw = false
	w.src.mu.Unlock()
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

// gateOf is the gate a refusal names, "" for none.
func gateOf(r map[string]any) string {
	e, _ := r["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	g, _ := d["gate"].(string)
	return g
}

// A bar's move reaches the agent's page, in its own browser or the app's web tab, from its holder only; one that cannot be made is
// refused, gate state. A device is refused it as unsupported, and a move not a bar's is a bad request.
func TestANavGoesOnlyToAPage(t *testing.T) {
	w := newWorld(t)
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.take", page+req()))
	result(t, c.call("screen.input", page+`,"event":{"kind":"nav","go":"open","url":"https://example.com/a"}`+req()))
	w.src.mu.Lock()
	got := w.src.inputs[len(w.src.inputs)-1]
	w.src.mu.Unlock()
	if got.Kind != "nav" || got.Go != "open" || got.URL != "https://example.com/a" {
		t.Errorf("the page got %+v", got)
	}
	for _, ev := range []string{`{"kind":"nav","go":"home"}`, `{"kind":"nav","go":"open","url":"example.com"}`} {
		if r := c.call("screen.input", page+`,"event":`+ev+req()); gateOf(r) != "" || refusal(r) == "" {
			t.Errorf("%s: %v", ev, r)
		}
	}
	const dev = `"agent":"a1","source":"sim"`
	result(t, c.call("screen.attach", dev))
	result(t, c.call("screen.take", dev+req()))
	if r := c.call("screen.input", dev+`,"event":{"kind":"nav","go":"back"}`+req()); gateOf(r) != "unsupported" {
		t.Errorf("a nav on a device: %v", r)
	}
	tab := newWorld(t)
	tab.hub.WebTab = func(agent string) string { return "t1" }
	tab.openTab()
	p := dial(t, tab.founder, "founder")
	result(t, p.call("screen.attach", page))
	reload := page + `,"event":{"kind":"nav","go":"reload"}`
	if r := p.call("screen.input", reload+req()); gateOf(r) != "input_holder" {
		t.Errorf("a nav on the web tab before a take: %v", r)
	}
	result(t, p.call("screen.take", page+req()))
	result(t, p.call("screen.input", reload+req()))
	tab.src.mu.Lock()
	got = tab.src.inputs[len(tab.src.inputs)-1]
	tab.src.mu.Unlock()
	if got.Kind != "nav" || got.Go != "reload" {
		t.Errorf("the web tab got %+v", got)
	}
	if ev, err := ParseInput(map[string]any{"kind": "nav", "go": "open", "url": "about:blank"}); err != nil || ev.Wire()["url"] != "about:blank" ||
		ev.Wire()["go"] != "open" {
		t.Errorf("an open: %+v %v", ev, err)
	}
}

// The end of a hold of an agent's page is told with who held it; a device's is not, and a page that never was held tells nothing.
func TestAPagesHoldThatEndsIsToldWithItsHolder(t *testing.T) {
	w := newWorld(t)
	gave := make(chan string, 4)
	w.hub.GaveBack = func(agent, name string) { gave <- agent + " " + name }
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.give_back", page+req()))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	result(t, c.call("screen.give_back", page+req()))
	select {
	case got := <-gave:
		if got != "a1 "+name {
			t.Errorf("told %q", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the give back was not told")
	}
	w.hub.HoldTab("a1", "Ann")
	if err := w.hub.GiveBackTab("a1", nil); err != nil {
		t.Fatal(err)
	}
	if got := <-gave; got != "a1 Ann" {
		t.Errorf("the web tab's end told %q", got)
	}
	select {
	case got := <-gave:
		t.Errorf("told more: %q", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestAPageIsOpenWhileTheBrowserRunsOrAWebTabIsDriven(t *testing.T) {
	w := newWorld(t)
	if w.hub.PageOpen("a1") {
		t.Error("open before any act")
	}
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	if !w.hub.PageOpen("a1") {
		t.Error("not open after an open")
	}
	w.hub.WebTab = func(agent string) string { return map[string]string{"a2": "tab1"}[agent] }
	if !w.hub.PageOpen("a2") || w.hub.PageOpen("a3") {
		t.Error("a driven web tab is a page; no tab is none")
	}
	var none *Hub
	if none.PageOpen("a1") {
		t.Error("a nil hub has a page")
	}
}
