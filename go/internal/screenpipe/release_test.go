package screenpipe

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestReleaseGivesTheCallersHoldBackAndTheViewShowsTheHolderMeanwhile(t *testing.T) {
	w := newWorld(t)
	changed := make(chan string, 100)
	w.hub.Changed = func(agent string) { changed <- agent }
	c := dial(t, w.founder, "founder")
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	result(t, c.call("screen.release", page+req())) // nobody holds it
	result(t, c.call("screen.attach", page))
	name := result(t, c.call("screen.take", page+req()))["holder"].(map[string]any)["name"].(string)
	heldRow := func() any { return w.hub.Sources("a1")[0].(map[string]any)["holder"] }
	if h, _ := heldRow().(map[string]any); h["kind"] != "person" || h["name"] != name {
		t.Errorf("the view's row while held: %v", heldRow())
	}
	refusal(a.call("screen.act", `"source":"browser","kind":"read"`))
	w.hub.mu.Lock()
	w.hub.holds[page1].name = "someone else"
	w.hub.mu.Unlock()
	if got := refusal(c.call("screen.release", page+req())); got != "someone else has the page" {
		t.Errorf("a release of another's hold: %q", got)
	}
	w.hub.mu.Lock()
	w.hub.holds[page1].name = name
	w.hub.mu.Unlock()
	for quiet := false; !quiet; { // the open's, attach's and take's tellings have all arrived
		select {
		case <-changed:
		case <-time.After(200 * time.Millisecond):
			quiet = true
		}
	}
	back := result(t, c.call("screen.release", page+req()))
	if h := back["holder"].(map[string]any); h["kind"] != "agent" {
		t.Errorf("the holder after a release: %v", h)
	}
	if _, _, released := w.src.counts(); released != 1 {
		t.Errorf("the release emptied the password fields %d times", released)
	}
	if got := w.heard(); len(got) != 1 || got[0] != "a1: "+name+" gave the page back" {
		t.Errorf("the agent was told %v", got)
	}
	select {
	case <-changed:
	case <-time.After(2 * time.Second):
		t.Error("the view was not told the hold ended")
	}
	if h := heldRow(); h != nil {
		t.Errorf("the view's row after the release still has %v", h)
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
}

var page1 = key{"a1", "browser"}

func TestReleaseFindsAHoldOfTheOwnBrowserAfterTheAgentMovedToTheWebTab(t *testing.T) {
	w := newWorld(t)
	var tab atomic.Value
	tab.Store("")
	w.hub.WebTab = func(string) string { return tab.Load().(string) }
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.take", page+req()))
	tab.Store("t1")
	result(t, c.call("screen.release", page+req()))
	w.hub.mu.Lock()
	left := w.hub.holds[page1]
	w.hub.mu.Unlock()
	if left != nil {
		t.Errorf("the own browser's hold stayed: %+v", left)
	}
}

// A hold taken over ends without a release from its holder: a device is released for it, so no touch stays down, and a page is not, as
// what was typed there is the new holder's to go on with.
func TestAForcedTakeReleasesADeviceAndNotAPage(t *testing.T) {
	for source, want := range map[string]int{"sim": 1, "browser": 0} {
		w := newWorld(t)
		at := `"agent":"a1","source":"` + source + `"`
		c, other := dial(t, w.founder, "founder"), dial(t, w.founder, "founder")
		result(t, c.call("screen.attach", at))
		result(t, other.call("screen.attach", at))
		result(t, c.call("screen.take", at+req()))
		w.hub.mu.Lock()
		w.hub.holds[key{"a1", source}].name = "someone else"
		w.hub.mu.Unlock()
		result(t, c.call("screen.take", at+`,"force":true`+req()))
		if _, _, released := w.src.counts(); released != want {
			t.Errorf("%s: released %d times, want %d", source, released, want)
		}
	}
}
