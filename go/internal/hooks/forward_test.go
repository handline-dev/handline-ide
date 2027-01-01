package hooks

import (
	"encoding/json"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestFirstPromptIsWorkingBeforeForwardReturns(t *testing.T) {
	tracker := &turns.Tracker{}
	tracker.Prepared("bob", "launch")
	tracker.Hook("bob", "SessionStart", map[string]any{"handline_launch": "launch"}, 1)
	started, release := make(chan struct{}), make(chan struct{})
	h := &Recorder{Home: t.TempDir(), Log: t.Logf, Turns: tracker, Forward: func(string, string, map[string]any, string, int64) (string, error) {
		close(started)
		<-release
		return "", nil
	}}
	done := make(chan error, 1)
	go func() {
		_, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "bob", "kind": "UserPromptSubmit", "data": map[string]any{"handline_launch": "launch"}, "at": json.Number("2"), "request_id": "prompt"})
		done <- err
	}()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("forward did not start")
	}
	view, err := h.ViewOf("bob")
	close(release)
	if err != nil || view.State != turns.Working || view.Unprompted {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSpoolIsHeardInFullBeforeForwarding(t *testing.T) {
	home := t.TempDir()
	for _, event := range []struct{ kind, id string }{{"Stop", "stop"}, {"UserPromptSubmit", "prompt"}} {
		if err := AppendSpool(home, "bob", event.kind, map[string]any{}, event.id, 100); err != nil {
			t.Fatal(err)
		}
	}
	started, release := make(chan struct{}), make(chan struct{})
	tracker := &turns.Tracker{}
	h := &Recorder{Home: home, Log: t.Logf, Turns: tracker, Forward: func(_, kind string, _ map[string]any, _ string, _ int64) (string, error) {
		if kind == "Stop" {
			close(started)
			<-release
		}
		return "", nil
	}}
	done := make(chan error, 1)
	go func() { _, err := h.Ingest(); done <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("forward did not start")
	}
	view, err := h.ViewOf("bob")
	close(release)
	if err != nil || view.State != turns.Working {
		t.Fatalf("view=%+v err=%v", view, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestLivePromptFollowsAnUnheardStopInTheSpool(t *testing.T) {
	home := t.TempDir()
	if err := AppendSpool(home, "bob", "Stop", map[string]any{}, "stop", 100); err != nil {
		t.Fatal(err)
	}
	tracker := &turns.Tracker{}
	h := &Recorder{Home: home, Log: t.Logf, Turns: tracker, Forward: func(string, string, map[string]any, string, int64) (string, error) { return "", nil }}
	_, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "bob", "kind": "UserPromptSubmit", "data": map[string]any{}, "at": json.Number("100"), "request_id": "prompt"})
	if err != nil || tracker.State("bob") != turns.Working {
		t.Fatalf("state=%v err=%v", tracker.State("bob"), err)
	}
}

// On a runner each event goes to the master, its own tracker hearing it first; while the master cannot be reached the event waits in
// the spool and goes, in order and once, when it can; one the master refuses is not sent again.
func TestARunnersHooksGoToTheMasterOrWaitInTheSpool(t *testing.T) {
	home := t.TempDir()
	type sent struct{ kind, rid string }
	var got []sent
	reachable, refuse := false, ""
	tracker := &turns.Tracker{}
	h := &Recorder{Home: home, Log: t.Logf, Turns: tracker, Forward: func(agent, kind string, _ map[string]any, rid string, _ int64) (string, error) {
		if !reachable {
			return "", ErrUnreached
		}
		if kind == refuse {
			return "", rpc.Refused("no", "not_on_node", "")
		}
		got = append(got, sent{kind, rid})
		return "keep going", nil
	}}
	record := func(kind, rid string, at int64) map[string]any {
		t.Helper()
		out, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "bob", "kind": kind, "data": map[string]any{},
			"at": json.Number(strconv.FormatInt(at, 10)), "request_id": rid})
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)
	}
	record("UserPromptSubmit", "r1", 1)
	if tracker.State("bob") != turns.Working {
		t.Fatal("the runner's tracker did not hear a spooled event")
	}
	record("Stop", "r2", 2)
	reachable, refuse = true, "Notification"
	if err := AppendSpool(home, "bob", "Notification", map[string]any{}, "r3", 3); err != nil {
		t.Fatal(err)
	}
	if n, err := h.Ingest(); err != nil || n != 3 {
		t.Fatalf("ingest: %d %v", n, err)
	}
	if len(got) != 2 || got[0] != (sent{"UserPromptSubmit", "r1"}) || got[1] != (sent{"Stop", "r2"}) {
		t.Fatalf("sent %v", got)
	}
	if n, _ := h.Ingest(); n != 0 {
		t.Fatalf("the spool was sent twice: %d", n)
	}
	if out := record("Stop", "r4", 4); out["nudge"] != "keep going" {
		t.Fatalf("the master's nudge did not come back: %v", out)
	}
	if tracker.State("bob") != turns.Idle {
		t.Fatal("the runner's tracker is not idle after the Stop")
	}
}

func TestSpoolRestoresTheTurnBeforeForwardingWithoutReplayingItOverANewerHook(t *testing.T) {
	home := t.TempDir()
	if err := AppendSpool(home, "bob", "UserPromptSubmit", map[string]any{}, "first", 10); err != nil {
		t.Fatal(err)
	}
	if err := AppendSpool(home, "bob", "Stop", map[string]any{"background_tasks": []any{}}, "stop", 10); err != nil {
		t.Fatal(err)
	}
	tracker := &turns.Tracker{}
	var forwarded int
	h := &Recorder{Home: home, Log: t.Logf, Turns: tracker, Forward: func(string, string, map[string]any, string, int64) (string, error) {
		forwarded++
		return "", nil
	}}
	if err := h.ReplayTurns(); err != nil || tracker.State("bob") != turns.Idle {
		t.Fatalf("replay state=%v err=%v", tracker.State("bob"), err)
	}
	tracker.Hook("bob", "UserPromptSubmit", map[string]any{}, 10)
	if count, err := h.Ingest(); err != nil || count != 2 || forwarded != 2 {
		t.Fatalf("ingest=%d forwarded=%d err=%v", count, forwarded, err)
	}
	if got := tracker.State("bob"); got != turns.Working {
		t.Fatalf("older Stop overwrote the new turn: %v", got)
	}
}
