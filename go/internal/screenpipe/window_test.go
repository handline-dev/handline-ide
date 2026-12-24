package screenpipe

import "testing"

// A controlled window is watched like any source: an act of the agent's control reaches its watchers with the box it pointed at, and a
// person's Take over ends the agent's control at once and turns its next act away until they give the window back.
func TestAControlledWindowShowsActsAndATakeOverEndsTheControl(t *testing.T) {
	w := newWorld(t)
	const win = `"agent":"a1","source":"window"`
	var revoked []string
	w.hub.Revoke = func(agent string) { revoked = append(revoked, agent) }
	c := dial(t, w.founder, "founder")
	result(t, c.call("screen.attach", win))

	w.hub.Acted("a1", "click", map[string]any{"x": 10.0, "y": 20.0, "width": 30.0, "height": 8.0})
	n := c.notice("screen_action", 0)
	box, _ := n["box"].(map[string]any)
	if n["source"] != "window" || n["act"] != "click" || box["width"] != float64(30) {
		t.Fatalf("the click: %v", n)
	}
	w.hub.Acted("a1", "type", nil)
	if n := c.notice("screen_action", 1); n["act"] != "type" || n["box"] != nil {
		t.Fatalf("typing has no box and is shown: %v", n)
	}
	if got := w.hub.HolderOf("a1", Window); got != "" {
		t.Fatalf("held by %q before a take", got)
	}

	result(t, c.call("screen.take", win+req()))
	if len(revoked) != 1 || revoked[0] != "a1" {
		t.Fatalf("a take over revoked %v", revoked)
	}
	name := w.hub.HolderOf("a1", Window)
	if name == "" {
		t.Fatal("the person does not hold the window")
	}
	c.giveBack(win)
	if len(revoked) != 1 {
		t.Fatalf("a give back revoked again: %v", revoked)
	}
	if got := w.hub.HolderOf("a1", Window); got != "" {
		t.Fatalf("still held by %q", got)
	}
	if got := w.heard(); len(got) != 1 || got[0] != "a1: "+name+" gave the window back" {
		t.Errorf("the agent was told %v", got)
	}
}
