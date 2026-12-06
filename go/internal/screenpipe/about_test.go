package screenpipe

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestSourcesNameWhatEachShows(t *testing.T) {
	w := newWorld(t)
	var mu sync.Mutex
	url := "https://a.test/"
	w.hub.About = func(agent, source string) map[string]string {
		mu.Lock()
		defer mu.Unlock()
		return map[string]string{"url": url, "title": "A"}
	}
	changes := make(chan string, 10)
	w.hub.Changed = func(agent string) { changes <- agent }
	told := func(why string) {
		t.Helper()
		select {
		case <-changes:
		case <-time.After(5 * time.Second):
			t.Fatalf("the view was not told: %s", why)
		}
	}
	quiet := func(why string) {
		t.Helper()
		select {
		case <-changes:
			t.Fatalf("the view was told: %s", why)
		case <-time.After(50 * time.Millisecond):
		}
	}
	a := dial(t, w.agent, "")
	result(t, a.call("screen.act", `"source":"browser","kind":"open"`))
	told("opened")
	told("in use")
	if got := fmt.Sprint(w.hub.Sources("a1")); got != "[map[in_use:true source:browser title:A url:https://a.test/]]" {
		t.Fatalf("after open: %s", got)
	}
	time.Sleep(50 * time.Millisecond) // the open's own read, before any view had the page, may tell once more
	for len(changes) > 0 {
		<-changes
	}
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	quiet("the page did not move")
	mu.Lock()
	url = "https://b.test/"
	mu.Unlock()
	result(t, a.call("screen.act", `"source":"browser","kind":"read"`))
	told("the page moved")
	if got := fmt.Sprint(w.hub.Sources("a1")); got != "[map[in_use:true source:browser title:A url:https://b.test/]]" {
		t.Errorf("after the move: %s", got)
	}
	w.hub.Refresh("a1", "browser")
	quiet("the view has the page it is on")

	w.hub.Captured("a1", "Xcode", "Main.swift")
	told("a window captured")
	if got := fmt.Sprint(w.hub.Sources("a1")[1]); got != "map[app:Xcode in_use:true source:window title:Main.swift]" {
		t.Errorf("the window: %s", got)
	}
	if got := fmt.Sprint(w.hub.Windows()); got != "[a1]" {
		t.Errorf("windows: %s", got)
	}
	w.hub.Captured("a1", "Xcode", "Main.swift")
	quiet("the same window again")
	w.hub.Closed("a1", Window)
	told("the window let go")
	if got := w.hub.Sources("a1"); len(got) != 1 || len(w.hub.Windows()) != 0 {
		t.Errorf("after the window closed: %v", got)
	}
	if r := a.call("screen.attach", `"agent":"a1","source":"window"`); r["error"] == nil {
		t.Error("a window has no pictures to watch")
	}
}
