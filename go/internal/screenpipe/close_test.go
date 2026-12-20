package screenpipe

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

func TestClosingASourceShutsItEndsItsWatchAndHoldAndDropsItFromTheView(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	var shut []string
	var shutErr error
	w.hub.Shut = func(agent, source string) error {
		mu.Lock()
		defer mu.Unlock()
		shut = append(shut, agent+"/"+source)
		return shutErr
	}
	shutCalls := func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(shut, " ") }
	a := dial(t, w.agent, "")
	c := dial(t, w.founder, "founder")
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	result(t, c.call("screen.attach", page))
	result(t, c.call("screen.take", page+req()))

	w.hub.mu.Lock()
	mine := w.hub.holds[key{"a1", "browser"}].name
	w.hub.holds[key{"a1", "browser"}].name = "someone else"
	w.hub.mu.Unlock()
	if got := refusal(c.call("screen.close", page+req())); got != "someone else has the page" {
		t.Errorf("a close while another holds it: %q", got)
	}
	if s := shutCalls(); s != "" {
		t.Errorf("shut while another held it: %s", s)
	}
	w.hub.mu.Lock()
	w.hub.holds[key{"a1", "browser"}].name = mine
	w.hub.mu.Unlock()

	shutErr = errors.New("busy")
	if got := refusal(c.call("screen.close", page+req())); got != "<@a1>'s browser could not be closed: busy" {
		t.Errorf("a close that could not shut down: %q", got)
	}
	shutErr = nil
	if got := result(t, c.call("screen.close", page+req())); got["said"] != "closed <@a1>'s browser" {
		t.Errorf("close: %v", got)
	}
	if s := shutCalls(); s != "a1/browser a1/browser" {
		t.Errorf("shut: %s", s)
	}
	if n := c.notice("screen_ended", 0); n["source"] != "browser" {
		t.Errorf("ended: %v", n)
	}
	w.hub.mu.Lock()
	holds := len(w.hub.holds)
	w.hub.mu.Unlock()
	if holds != 0 {
		t.Errorf("%d holds left after the close", holds)
	}
	if got := w.hub.Sources("a1"); len(got) != 0 {
		t.Errorf("the view after the close: %v", got)
	}
	result(t, c.call("screen.close", page+req())) // nothing open: accepted
}

func TestClosingAWindowForgetsItAndARunnersSourceClosesOnTheRunner(t *testing.T) {
	w := newWorld(t)
	var calls []string
	w.hub.Shut = func(agent, source string) error { calls = append(calls, "here "+agent+"/"+source); return nil }
	w.hub.Node = func(agent string) string {
		if agent == "r1" {
			return "n1"
		}
		return ""
	}
	w.hub.Call = func(node, method string, params map[string]any) (map[string]any, error) {
		calls = append(calls, fmt.Sprint(node, " ", method, " ", params["agent"], "/", params["source"]))
		if params["source"] == "browser" {
			return nil, errors.New("down")
		}
		return map[string]any{"accepted": true}, nil
	}
	c := dial(t, w.founder, "founder")
	w.hub.Captured("a1", "Simulator", "iPhone 16")
	result(t, c.call("screen.close", `"agent":"a1","source":"window"`+req()))
	if got := w.hub.Sources("a1"); len(got) != 0 {
		t.Errorf("the window after the close: %v", got)
	}
	result(t, c.call("screen.close", `"agent":"r1","source":"sim"`+req()))
	if got := refusal(c.call("screen.close", `"agent":"r1","source":"browser"`+req())); got != "r1's browser could not be closed: down" {
		t.Errorf("a runner that could not close it: %q", got)
	}
	w.hub.mu.Lock()
	w.hub.holds[webTab("a1")] = &hold{kind: "person", name: "someone else"}
	w.hub.mu.Unlock()
	if got := refusal(c.call("screen.close", page+req())); got != "someone else has the page" {
		t.Errorf("a close while another holds the web tab: %q", got)
	}
	if got := strings.Join(calls, "; "); got != "n1 runner.screen.close r1/sim; n1 runner.screen.close r1/browser" {
		t.Errorf("calls: %s", got)
	}
	if got := refusal(c.call("screen.close", `"agent":"a1","source":"tv"`+req())); !strings.Contains(got, "source is one of") {
		t.Errorf("an unknown source: %q", got)
	}
}
