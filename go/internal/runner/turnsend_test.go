package runner

import (
	"encoding/json"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestForwardedHookKeepsItsMicrosecondStamp(t *testing.T) {
	q := storetest.Open(t)
	home := t.TempDir()
	link := forwardTestLink(t, func(_ *rpc.Conn, request map[string]any) (any, error) {
		params := request["params"].(map[string]any)
		data := params["data"].(map[string]any)
		at, _ := rpc.AsInt(params["at"])
		if err := hooks.Apply(q, home, "bob", "Stop", data, "request", at); err != nil {
			return nil, err
		}
		return map[string]any{}, nil
	})
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}, link: link, turnSent: make(chan struct{}, 1), changed: map[string]bool{}}
	at := time.Now().Unix() - 1
	stamp := json.Number("1234567890123456")
	if _, err := r.sendHook("bob", "Stop", map[string]any{"session_id": "s", "hook_us": stamp}, "request", at); err != nil {
		t.Fatal(err)
	}
	var got int64
	if err := q.QueryRow("SELECT json_extract(payload,'$.hook_us') FROM events WHERE agent='bob' AND kind='Stop'").Scan(&got); err != nil || got != 1234567890123456 {
		t.Fatalf("stamp=%d err=%v", got, err)
	}
}

func TestOldTrackerViewIsNotRelabelledAsANewLaunch(t *testing.T) {
	tracker := &turns.Tracker{}
	tracker.Hook("agent", "Stop", map[string]any{"handline_launch": "old"}, 1)
	reports := make(chan map[string]any, 1)
	link := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) { reports <- params; return map[string]any{}, nil })
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}, link: link, stop: make(chan struct{}), turnSent: make(chan struct{}, 1), changed: map[string]bool{}, turns: tracker, hooks: &hooks.Recorder{Home: home, Turns: tracker}, sessions: map[string]session{"agent": {Launch: "new"}}}
	r.wg.Add(1)
	go r.sendTurns()
	defer func() { close(r.stop); r.wg.Wait() }()
	r.tellTurn("agent")
	select {
	case report := <-reports:
		view := report["view"].(map[string]any)
		state, ok := rpc.AsInt(view["state"])
		if !ok || state != int64(turns.Unknown) || view["launch"] != "new" {
			t.Fatalf("view=%v", view)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("view was not sent")
	}
}

func TestTurnFenceHearsTheWholeSpoolBeforeTheFirstView(t *testing.T) {
	home := t.TempDir()
	tracker := &turns.Tracker{}
	recorder := &hooks.Recorder{Home: home, Turns: tracker}
	if err := hooks.AppendSpool(home, "bob", "Stop", map[string]any{}, "stop", 100); err != nil {
		t.Fatal(err)
	}
	hold := lock.Hook(home, "bob")
	if hold == nil {
		t.Fatal("hook lock unavailable")
	}
	defer hold.Release()
	reports := make(chan map[string]any, 8)
	link := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
		reports <- params
		return map[string]any{}, nil
	})
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}, link: link, stop: make(chan struct{}), turnSent: make(chan struct{}, 1), changed: map[string]bool{}, turns: tracker, hooks: recorder}
	r.wg.Add(1)
	go r.sendTurns()
	defer func() { close(r.stop); r.wg.Wait() }()
	r.tellTurn("alice")
	r.tellTurn("bob")
	select {
	case report := <-reports:
		if report["agent"] != "alice" {
			t.Fatalf("first report: %v", report)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("alice was held behind bob")
	}
	select {
	case report := <-reports:
		t.Fatalf("bob reported before the hook finished: %v", report)
	case <-time.After(300 * time.Millisecond):
	}
	if err := hooks.AppendSpool(home, "bob", "UserPromptSubmit", map[string]any{}, "prompt", 100); err != nil {
		t.Fatal(err)
	}
	hold.Release()
	select {
	case report := <-reports:
		view, ok := report["view"].(map[string]any)
		state, stateOK := rpc.AsInt(view["state"])
		if report["agent"] != "bob" || !ok || !stateOK || state != int64(turns.Working) {
			t.Fatalf("bob's first report: %v", report)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("bob was not reported")
	}
	hold = lock.Hook(home, "bob")
	if hold == nil {
		t.Fatal("second hook lock unavailable")
	}
	defer hold.Release()
	link2 := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
		reports <- params
		return map[string]any{}, nil
	})
	r.mu.Lock()
	r.link = link2
	r.mu.Unlock()
	r.tellTurn("bob")
	select {
	case report := <-reports:
		t.Fatalf("a new link reused the old fence: %v", report)
	case <-time.After(300 * time.Millisecond):
	}
	hold.Release()
	select {
	case report := <-reports:
		if report["agent"] != "bob" {
			t.Fatalf("new link report: %v", report)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("new link did not report bob")
	}
}

func TestFailedTurnReportIsRetriedOnTheSameLink(t *testing.T) {
	var calls atomic.Int32
	delivered := make(chan struct{}, 1)
	link := forwardTestLink(t, func(_ *rpc.Conn, _ map[string]any) (any, error) {
		if calls.Add(1) == 1 {
			return nil, rpc.Refused("temporary", "temporary", "")
		}
		delivered <- struct{}{}
		return map[string]any{}, nil
	})
	r := &Runner{cfg: Config{Log: t.Logf}, link: link, stop: make(chan struct{}), turnSent: make(chan struct{}, 1), changed: map[string]bool{}, turns: &turns.Tracker{}}
	r.wg.Add(1)
	go r.sendTurns()
	defer func() { close(r.stop); r.wg.Wait() }()
	r.tellTurn("agent")
	select {
	case <-delivered:
	case <-time.After(5 * time.Second):
		t.Fatal("the failed turn report was not retried")
	}
}

func TestTurnReportNotOnNodeIsNotRetried(t *testing.T) {
	called := make(chan struct{}, 2)
	link := forwardTestLink(t, func(_ *rpc.Conn, _ map[string]any) (any, error) {
		called <- struct{}{}
		return nil, rpc.Refused("not here", "not_on_node", "")
	})
	r := &Runner{cfg: Config{Log: t.Logf}, link: link, stop: make(chan struct{}), turnSent: make(chan struct{}, 1), changed: map[string]bool{}, turns: &turns.Tracker{}}
	r.wg.Add(1)
	go r.sendTurns()
	defer func() { close(r.stop); r.wg.Wait() }()
	r.tellTurn("agent")
	select {
	case <-called:
	case <-time.After(5 * time.Second):
		t.Fatal("the report was not sent")
	}
	select {
	case <-called:
		t.Fatal("a report for an agent no longer on the runner was retried")
	case <-time.After(1500 * time.Millisecond):
	}
}
