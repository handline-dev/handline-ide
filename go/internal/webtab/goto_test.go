package webtab

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

const devServer = `"url":"http://localhost:8731/"`

// opens is ann's webtab.open with params, its answer on the channel.
func opens(a *peer, id, params string) chan map[string]any {
	got := make(chan map[string]any, 1)
	go func() { got <- a.call("webtab.open", fmt.Sprintf(`%s,"request_id":%q`, params, id)) }()
	return got
}

// An agent that has a tab goes to another address in it: the app is asked to ready the tab's page for it, with the runner the agent runs
// on, and the agent is given the endpoint the app tells then, new where the page was made anew.
func TestAnAgentsTabIsReadiedForEachAddress(t *testing.T) {
	c := newCluster(t)
	direct := true
	c.onRunner(&direct)
	f := newFakePage(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"used":1000,"readies":true,"request_id":"m1"`))
	got := opens(a, "o1", `"url":"https://example.com/"`)
	ask := mini.notice("webtab_open")
	if ask["url"] != "https://example.com/" {
		t.Fatalf("the address is not in the ask: %v", ask)
	}
	result(t, tellAt(t, mini, "t1", f.endpoint(hexToken("1a")), fmt.Sprintf(`,"open":%q`, ask["open"])))
	if user := mini.notice("webtab_user"); user["node"] != "n1" {
		t.Fatalf("the app is not told where the agent runs: %v", user)
	}
	result(t, tellAt(t, mini, "t1", f.endpoint(hexToken("1b")), ""))
	result(t, <-got)

	for i, token := range []string{hexToken("1c"), hexToken("1c")} { // made anew, then left as it is
		got = opens(a, fmt.Sprintf("g%d", i), devServer)
		ask = mini.notice("webtab_go")
		if ask["tab"] != "t1" || ask["url"] != "http://localhost:8731/" || ask["node"] != "n1" {
			t.Fatalf("ask: %v", ask)
		}
		result(t, tellAt(t, mini, "t1", f.endpoint(token), fmt.Sprintf(`,"open":%q`, ask["open"])))
		if r := result(t, <-got); r["tab"] != "t1" || r["endpoint"] != f.endpoint(token) {
			t.Fatalf("answer %d: %v", i, r)
		}
	}
	if r := result(t, a.call("webtab.open", `"request_id":"o2"`)); r["endpoint"] != f.endpoint(hexToken("1c")) {
		t.Fatalf("an open of no address: %v", r)
	}
	quiet(t, mini, "after an open of no address")
}

// A tab that is not readied is refused by a gate hl tells the agent, never as if there were no web tab; an answer that comes late closes
// nothing, and a person's close ends the wait.
func TestATabNotReadiedIsSaidToItsAgent(t *testing.T) {
	c := newCluster(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"used":1000,"readies":true,"request_id":"m1"`))
	c.open(a, mini, "t1", 4100)
	c.tabs.Wait = 50 * time.Millisecond
	late := opens(a, "g1", devServer)
	ask := mini.notice("webtab_go")
	if _, has := ask["node"]; has {
		t.Fatalf("an agent on this machine has no runner: %v", ask)
	}
	if m := <-late; gate(m) != ErrAwayGate || !strings.Contains(errText(m), "Mac mini") {
		t.Fatalf("in no time: %v", m)
	}
	result(t, tell(t, mini, "t1", 4102, fmt.Sprintf(`,"open":%q`, ask["open"])))
	quiet(t, mini, "after a late answer")
	c.tabs.Wait = 0
	shut := opens(a, "g2", devServer)
	mini.notice("webtab_go")
	result(t, mini.call("webtab.drop", `"tab":"t1","closed":true,"request_id":"d1"`))
	if m := <-shut; gate(m) != ErrClosedGate {
		t.Fatalf("closed meanwhile: %v", m)
	}
}

// An app that does not say it readies tabs is not asked: the tab is given as it is.
func TestAnAppThatReadiesNoTabIsNotAsked(t *testing.T) {
	c := newCluster(t)
	mini, a := c.local(), c.agent()
	result(t, mini.call("webtab.serve", `"used":1000,"request_id":"m1"`))
	c.open(a, mini, "t1", 4100)
	if r := result(t, a.call("webtab.open", devServer+`,"request_id":"g1"`)); r["tab"] != "t1" {
		t.Fatalf("answer: %v", r)
	}
	quiet(t, mini, "an app that readies no tab")
}

// While a tab is readied, another open of its agent's is refused, a person who takes the page ends the wait, and so does its app going.
// An agent that moved to a runner since it was given the tab is asked for there, and the app is told so again.
func TestWhatEndsTheWaitForAReadiedTab(t *testing.T) {
	c := newCluster(t)
	var mu sync.Mutex
	node, holder := "", ""
	c.tabs.Hooks.Runner = func(string) (string, bool) { mu.Lock(); defer mu.Unlock(); return node, true }
	c.tabs.Hooks.Held = func(string) string { mu.Lock(); defer mu.Unlock(); return holder }
	set := func(v *string, to string) { mu.Lock(); defer mu.Unlock(); *v = to }
	air, a, also := c.device("air", "10.0.0.1"), c.agent(), c.agent()
	result(t, air.call("webtab.serve", `"used":1000,"readies":true,"request_id":"m1"`))
	c.open(a, air, "t1", 4100)
	set(&node, "n2")
	waits := opens(a, "g1", `"url":"HTTP://localhost:8731/"`)
	if ask := air.notice("webtab_go"); ask["node"] != "n2" {
		t.Fatalf("ask: %v", ask)
	}
	if m := also.call("webtab.open", devServer+`,"request_id":"g2"`); gate(m) != "input_holder" {
		t.Fatalf("a second open: %v", m)
	}
	set(&holder, "Ann")
	result(t, air.call("webtab.held", `"tab":"t1","request_id":"h1"`))
	result(t, tell(t, air, "t1", 4101, ""))
	if m := <-waits; gate(m) != "input_holder" || !strings.Contains(errText(m), "Ann") {
		t.Fatalf("taken meanwhile: %v", m)
	}
	set(&holder, "")
	result(t, air.call("webtab.serve", `"readies":true,"request_id":"m2"`))
	if user := air.notice("webtab_user"); user["node"] != "n2" {
		t.Fatalf("told again: %v", user)
	}
	waits = opens(a, "g3", devServer)
	air.notice("webtab_go")
	air.cl.Close()
	if m := <-waits; gate(m) != ErrAwayGate {
		t.Fatalf("its app went: %v", m)
	}
}
