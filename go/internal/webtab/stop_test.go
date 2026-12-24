package webtab

import "testing"

// A stop of an agent's use of its tab leaves the tab open and nobody's, refuses the agent's mine and use with the stopped gate until it
// opens a new page (which tells the hub), and an undo gives the tab back.
func TestAStoppedTabIsThePersonsAndTheAgentIsRefused(t *testing.T) {
	c := newCluster(t)
	stopped, reopened := false, 0
	c.tabs.Hooks.Stopped = func(string) bool { return stopped }
	c.tabs.Hooks.Reopened = func(string) { reopened++ }
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"request_id":"m1"`))
	c.open(a, mini, "t1", 4100)
	stopped = true
	c.tabs.Stop(c.ann)
	if n := mini.notice("webtab_user"); n["tab"] != "t1" || n["agent"] != nil {
		t.Fatalf("the tab was not let go of: %v", n)
	}
	if _, _, ok := c.tabs.Mine(c.ann); ok {
		t.Fatal("the agent still has the tab")
	}
	for _, call := range []string{`webtab.mine`, `webtab.use`} {
		got := a.call(call, `"tab":"t1","request_id":"x-`+call+`"`)
		if gate(got) != StoppedGate || errText(got) == "" {
			t.Errorf("%s after a stop: %v", call, got)
		}
	}
	c.tabs.Unstop(c.ann)
	stopped = false
	if n := mini.notice("webtab_user"); n["tab"] != "t1" || n["agent"] != c.ann {
		t.Fatalf("an undo did not give the tab back: %v", n)
	}
	if _, _, ok := c.tabs.Mine(c.ann); !ok {
		t.Fatal("the agent has no tab after the undo")
	}
	if reopened != 1 {
		t.Fatalf("the open told the hub %d times", reopened)
	}
}
