package screenpipe

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

func stopGate(r map[string]any) any {
	e, _ := r["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	return d["gate"]
}

func rowOf(h *Hub, source string) map[string]any {
	for _, r := range h.Sources("a1") {
		if row := r.(map[string]any); row["source"] == source {
			return row
		}
	}
	return nil
}

// An agent's web tab is in use as long as it has the tab, not 20 s after its last action; its own browser keeps the 20 s rule.
func TestAWebTabIsInUseWhileTheAgentHasIt(t *testing.T) {
	w := newWorld(t)
	tab := "t1"
	w.hub.WebTab = func(string) string { return tab }
	w.openTab()
	if row := rowOf(w.hub, "browser"); row == nil || row["in_use"] != true {
		t.Fatalf("a web tab the agent has, no action yet: %v", row)
	}
	tab = ""
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	w.hub.Now = func() time.Time { return time.Now().Add(time.Hour) }
	if row := rowOf(w.hub, "browser"); row["in_use"] != false {
		t.Fatalf("an own browser long after its last action: %v", row)
	}
}

// A login need marks the source, keeps it in use, and is answered done once a person held the page and gave it back; one whose wait
// ran out is kept and says so; a stop ends it.
func TestALoginNeedWaitsForAPersonsHoldToEnd(t *testing.T) {
	w := newWorld(t)
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, p.call("screen.attach", page))
	waiting := func() chan map[string]any {
		c, id := make(chan map[string]any, 1), req()
		go func() { c <- a.call("screen.need", `"source":"browser","for":"sign in to the bank"`+id) }()
		deadline := time.Now().Add(5 * time.Second)
		for rowOf(w.hub, "browser")["needs"] == nil && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		return c
	}
	done := waiting()
	row := rowOf(w.hub, "browser")
	if row["needs"] != "login" || row["needs_for"] != "sign in to the bank" || row["in_use"] != true {
		t.Fatalf("the row of a source that needs a login: %v", row)
	}
	if n := p.notice("screen_needs", 0); n == nil {
		t.Fatal("the watcher was not told")
	}
	select {
	case r := <-done:
		t.Fatalf("answered before a person came: %v", r)
	case <-time.After(100 * time.Millisecond):
	}
	result(t, p.call("screen.take", page+req()))
	select {
	case r := <-done:
		t.Fatalf("answered while the person holds the page: %v", r)
	case <-time.After(100 * time.Millisecond):
	}
	p.giveBack(page)
	if r := result(t, <-done); r["done"] != true {
		t.Fatalf("after the person gave it back: %v", r)
	}
	if rowOf(w.hub, "browser")["needs"] != nil {
		t.Fatal("the need stays after it was answered")
	}

	w.hub.NeedWait = 50 * time.Millisecond
	if r := result(t, <-func() chan map[string]any { return waiting() }()); r["done"] != false {
		t.Fatalf("a wait that ran out: %v", r)
	}
	if rowOf(w.hub, "browser")["needs"] != "login" {
		t.Fatal("the mark went with the wait's end")
	}
	w.hub.NeedWait = time.Minute
	done = waiting()
	result(t, p.call("screen.stop", `"agent":"a1","source":"browser"`+req()))
	if got := stopGate(<-done); got != StoppedGate {
		t.Fatalf("a stop did not end the wait: %v", got)
	}
	if rowOf(w.hub, "browser")["needs"] != nil {
		t.Fatal("a stop left the need")
	}
}

// A stop refuses the agent's next act on each kind of source, can be undone within its window, and ends with the agent's next task.
func TestAStopRefusesTheNextActAndUndoGivesItBack(t *testing.T) {
	w := newWorld(t)
	stopped := map[string]int{}
	w.hub.StopTab = func(string) { stopped["stop"]++ }
	w.hub.UnstopTab = func(string) { stopped["undo"]++ }
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	now := time.Now()
	w.hub.Now = func() time.Time { return now }
	for _, source := range []string{"browser", "sim"} {
		result(t, a.call("screen.act", `"source":"`+source+`","kind":"read"`))
		result(t, p.call("screen.stop", `"agent":"a1","source":"`+source+`"`+req()))
		if got := refusal(a.call("screen.act", `"source":"`+source+`","kind":"read"`)); !strings.Contains(got, "the owner stopped your use of this") {
			t.Errorf("%s: act after a stop: %q", source, got)
		}
		if rowOf(w.hub, source)["stopped"] == nil {
			t.Errorf("%s: the row does not say it is stopped", source)
		}
		result(t, p.call("screen.stop", `"agent":"a1","source":"`+source+`","undo":true`+req()))
		result(t, a.call("screen.act", `"source":"`+source+`","kind":"read"`))
		if rowOf(w.hub, source)["stopped"] != nil {
			t.Errorf("%s: undone but still stopped", source)
		}
	}
	if got := refusal(p.call("screen.stop", `"agent":"a1","source":"sim","undo":true`+req())); got == "" {
		t.Error("an undo of nothing was accepted")
	}
	result(t, p.call("screen.stop", `"agent":"a1","source":"sim"`+req()))
	now = now.Add(time.Minute)
	if got := refusal(p.call("screen.stop", `"agent":"a1","source":"sim","undo":true`+req())); !strings.Contains(got, "too late") {
		t.Errorf("an undo past its window: %q", got)
	}
	if refusal(a.call("screen.act", `"source":"sim","kind":"read"`)) == "" {
		t.Error("the stop ended with its window")
	}
	w.hub.Unstop("a1") // the agent's next task
	result(t, a.call("screen.act", `"source":"sim","kind":"read"`))
	w.hub.Captured("a1", "Notes", "n")
	result(t, p.call("screen.stop", `"agent":"a1","source":"window"`+req()))
	if rowOf(w.hub, "window")["stopped"] == nil {
		t.Error("a window's row does not say it is stopped")
	}
	if stopped["stop"] != 1 || stopped["undo"] != 1 {
		t.Errorf("the web tab was told %v", stopped)
	}
	if got := refusal(a.call("screen.stop", `"agent":"a1","source":"sim"`+req())); got == "" {
		t.Error("an agent stopped its own use")
	}
}

// A need ends with its web tab or its page closed, and the watchers are told; a stop of a source the agent has not is refused.
func TestALoginNeedEndsWithItsPageAndAStopNeedsAPage(t *testing.T) {
	w := newWorld(t)
	a, p := dial(t, w.agent, ""), dial(t, w.founder, "founder")
	if got := refusal(p.call("screen.stop", `"agent":"a1","source":"browser"`+req())); got == "" {
		t.Fatal("a stop of a browser the agent has not was accepted")
	}
	var tab atomic.Uint64
	tab.Store(1)
	w.hub.TabUse = func(string) uint64 { return tab.Load() }
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	result(t, p.call("screen.attach", page))
	done, id := make(chan map[string]any, 1), req()
	go func() { done <- a.call("screen.need", `"source":"browser","for":"sign in"`+id) }()
	deadline := time.Now().Add(5 * time.Second)
	for rowOf(w.hub, "browser")["needs"] == nil && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	tab.Store(0)
	w.hub.TabGone("a1")
	if got := refusal(<-done); !strings.Contains(got, "was closed") {
		t.Fatalf("a need of a page that went: %q", got)
	}
	if n := p.notice("screen_needs", 1); n == nil {
		t.Fatal("the watcher was not told the need is over")
	}
	if rowOf(w.hub, "browser")["needs"] != nil {
		t.Fatal("the need stays after its page went")
	}
}

func TestLoginWaitEndsWhenOwnBrowserChangesToTab(t *testing.T) {
	var tab atomic.Uint64
	h := &Hub{TabUse: func(string) uint64 { return tab.Load() }}
	h.init()
	k := key{"a1", "browser"}
	n := &need{done: make(chan struct{})}
	h.needs[k] = n
	tab.Store(1)
	h.TabGone(k.agent)
	if n.ended != "closed" || h.needs[k] != nil {
		t.Fatal("the old browser's wait did not end")
	}
	next := &need{tab: 1, done: make(chan struct{})}
	h.needs[k] = next
	h.TabGone(k.agent)
	if next.ended != "" {
		t.Fatal("late news ended the current wait")
	}
	tab.Store(2)
	h.settleNeed(k)
	if next.ended != "closed" {
		t.Fatal("a hold on another tab did not end the old wait")
	}
}

func TestLoginWaitOnlySeesItsBrowsersHold(t *testing.T) {
	h := &Hub{TabUse: func(string) uint64 { return 1 }}
	h.init()
	k := key{"a1", "browser"}
	n := &need{tab: 1, done: make(chan struct{})}
	h.needs[k] = n
	h.holds[k] = &hold{}
	h.settleNeed(k)
	delete(h.holds, k)
	h.settleNeed(k)
	if n.held || n.ended != "" {
		t.Fatal("the own browser's hold affected the tab's wait")
	}
	h.holds[webTab(k.agent)] = &hold{tabUse: 1}
	h.settleNeed(k)
	delete(h.holds, webTab(k.agent))
	h.settleNeed(k)
	if n.ended != "done" {
		t.Fatal("the tab's hold did not complete its wait")
	}
	h.TabUse = func(string) uint64 { return 0 }
	own := &need{done: make(chan struct{})}
	h.needs[k] = own
	h.holds[webTab(k.agent)] = &hold{tabUse: 1}
	h.settleNeed(k)
	delete(h.holds, webTab(k.agent))
	h.settleNeed(k)
	if own.held || own.ended != "" {
		t.Fatal("the old tab's hold affected the own browser's wait")
	}
}

// A call that hangs up after its need was replaced ends nothing: the need that took its place stays.
func TestAHungUpCallLeavesTheNeedThatTookItsPlace(t *testing.T) {
	h := &Hub{}
	h.init()
	k := key{"a1", "browser"}
	old, next := &need{done: make(chan struct{}), ended: "closed"}, &need{done: make(chan struct{})}
	h.needs[k] = next
	h.hungUp(k, old)
	if h.needs[k] != next || next.ended != "" {
		t.Fatalf("the need after an older call hung up: %v %q", h.needs[k], next.ended)
	}
}

// A need's end is queued for the watchers before mu is let go: a need that takes its place is told after it, never hidden by it.
func TestANeedsEndIsQueuedBeforeAnotherCanTakeItsPlace(t *testing.T) {
	k := key{"a1", "browser"}
	ends := map[string]func(*Hub, *need){
		"its tab goes":   func(h *Hub, _ *need) { h.TabGone(k.agent) },
		"its call ends":  func(h *Hub, n *need) { h.hungUp(k, n) },
		"a stop":         func(h *Hub, _ *need) { h.endNeedOf(k, "stopped") },
		"the hold's end": func(h *Hub, _ *need) { h.settleNeed(k) },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			h := &Hub{}
			h.init()
			n := &need{tab: 1, held: true, done: make(chan struct{})}
			h.needs[k] = n
			h.chans[k] = &channel{watchers: map[*rpc.Conn]*watcher{nil: {live: true}}}
			queue := &sendQueue{} // one that looks run already: the notice stays in it
			h.sends = map[key]*sendQueue{k: queue}
			h.sendMu.Lock() // the notice cannot be queued yet
			ended := make(chan struct{})
			go func() { end(h, n); close(ended) }()
			for until := time.Now().Add(100 * time.Millisecond); time.Now().Before(until); time.Sleep(time.Millisecond) {
				if !h.mu.TryLock() {
					continue
				}
				_, waits := h.needs[k]
				h.mu.Unlock()
				if !waits {
					h.sendMu.Unlock()
					t.Fatal("mu was let go with the need ended and its end not queued")
				}
			}
			h.sendMu.Unlock()
			<-ended
			if len(queue.waiting) != 1 {
				t.Fatalf("queued notices: %d", len(queue.waiting))
			}
		})
	}
}

// Calls that wait on one need are told nothing of each other's end: it stays while one of them waits, and goes with the last.
func TestALoginNeedStaysWhileACallWaitsOnIt(t *testing.T) {
	w := newWorld(t)
	first, second := dial(t, w.agent, ""), dial(t, w.agent, "")
	result(t, first.call("screen.act", `"source":"browser","kind":"read"`))
	wait := func(p *client, what string) chan map[string]any {
		got, id := make(chan map[string]any, 1), req()
		go func() { got <- p.call("screen.need", `"source":"browser","for":"`+what+`"`+id) }()
		deadline := time.Now().Add(5 * time.Second)
		for rowOf(w.hub, "browser")["needs_for"] != what {
			if time.Now().After(deadline) {
				t.Fatalf("the wait %q did not begin", what)
			}
			time.Sleep(5 * time.Millisecond)
		}
		return got
	}
	wait(first, "one")
	stays := wait(second, "two")
	_ = first.cl.Close()
	select {
	case r := <-stays:
		t.Fatalf("answered as the other call hung up: %v", r)
	case <-time.After(200 * time.Millisecond):
	}
	if rowOf(w.hub, "browser")["needs"] != "login" {
		t.Fatal("the need went with one of its two calls")
	}
	_ = second.cl.Close()
	deadline := time.Now().Add(5 * time.Second)
	for rowOf(w.hub, "browser")["needs"] != nil {
		if time.Now().After(deadline) {
			t.Fatal("the need stays with no call waiting")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A wait that moves with its page is of a login there: a hold of the page it left does not answer it.
func TestAMovedLoginNeedForgetsTheHoldOfThePageItLeft(t *testing.T) {
	h := &Hub{TabUse: func(string) uint64 { return 2 }}
	h.init()
	k := key{"a1", "browser"}
	n := &need{tab: 1, held: true, done: make(chan struct{})}
	h.needs[k] = n
	h.TabMoved(k.agent)
	h.settleNeed(k)
	if h.needs[k] != n || n.tab != 2 || n.ended != "" {
		t.Fatalf("the moved need: %v tab %d %q", h.needs[k], n.tab, n.ended)
	}
	own := &need{done: make(chan struct{})}
	h.needs[k] = own
	h.TabMoved(k.agent)
	if own.tab != 0 {
		t.Fatalf("a wait on the agent's own browser became a tab's: %d", own.tab)
	}
}
