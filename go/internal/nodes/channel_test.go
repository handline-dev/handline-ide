package nodes

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAChannelPickIsAnsweredUntilAHeartbeatShowsTheAppOnIt(t *testing.T) {
	r := registry(t)
	link := &rpc.Conn{}
	r.links["n1"] = link
	app := func(channel string) map[string]any {
		return map[string]any{"version": "v1", "platform": runner.Platform(), "app": map[string]any{"version": "0.1", "channel": channel, "own": "stable"}}
	}
	r.Hear("n1", runner.Beat{Version: "v1", Platform: runner.Platform()}, time.Now())
	if err := r.SetAppChannel("n1", "nightly", nil); err == nil || !strings.Contains(err.Error(), "no Mac app") {
		t.Fatalf("no app: %v", err)
	}
	if _, err := r.heartbeat(link, app("stable")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- r.SetAppChannel("n1", "nightly", nil) }()
	var reply map[string]any
	for end := time.Now().Add(10 * time.Second); reply["app_channel"] == nil; time.Sleep(time.Millisecond) {
		got, err := r.heartbeat(link, app("stable"))
		if err != nil || time.Now().After(end) {
			t.Fatalf("no app_channel in the answer: %v %v", got, err)
		}
		reply = got.(map[string]any)
	}
	if c := reply["app_channel"].(*runner.AppChannel); c.Pick != "nightly" {
		t.Fatalf("the pick: %+v", c)
	}
	select {
	case err := <-done:
		t.Fatalf("answered before the app took it: %v", err)
	default:
	}
	got, err := r.heartbeat(link, app("nightly"))
	if err != nil || got.(map[string]any)["app_channel"] != nil {
		t.Fatalf("the answer once the app shows it: %v %v", got, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("taken, yet: %v", err)
	}

	first := make(chan error, 1) // a later pick replaces one not taken, which is refused at once
	go func() { first <- r.SetAppChannel("n1", "canary", nil) }()
	waitAsk(t, r)
	second := make(chan error, 1)
	go func() { second <- r.SetAppChannel("n1", "stable", nil) }()
	if err := <-first; err == nil || !strings.Contains(err.Error(), "replaced") {
		t.Fatalf("the replaced pick: %v", err)
	}
	waitAsk(t, r)
	if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()}); err != nil { // the app quit
		t.Fatal(err)
	}
	if err := <-second; err == nil || !strings.Contains(err.Error(), "no Mac app") {
		t.Fatalf("the app closed while it waited: %v", err)
	}

	if _, err := r.heartbeat(link, app("nightly")); err != nil {
		t.Fatal(err)
	}
	r.ChannelWait = 20 * time.Millisecond // reset: the build's own, and the ask dropped when no heartbeat shows it
	if err := r.SetAppChannel("n1", "", nil); err == nil || !strings.Contains(err.Error(), "did not take the channel") {
		t.Fatalf("no heartbeat: %v", err)
	}
	stop := make(chan struct{})
	close(stop)
	r.ChannelWait = time.Minute
	if err := r.SetAppChannel("n1", "", stop); err == nil || !strings.Contains(err.Error(), "call ended") {
		t.Fatalf("the caller hung up: %v", err)
	}
	if r.chanAsks["n1"] != nil {
		t.Fatal("the ask was kept after the refusal")
	}
}

// waitAsk waits until a pick of n1 is asked.
func waitAsk(t *testing.T, r *Registry) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		r.mu.Lock()
		got := r.chanAsks["n1"] != nil
		r.mu.Unlock()
		if got {
			return
		}
		if time.Now().After(end) {
			t.Fatal("no pick asked")
		}
	}
}
