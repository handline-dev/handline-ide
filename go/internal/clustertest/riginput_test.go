package clustertest

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/taskboard/handoff"
)

func TestRunnerTerminalTakesLongNotice(t *testing.T) {
	r := newRig(t)
	runner := joined.NodeIDOf(r.c.Runners[0].Home)
	if _, err := r.q.Exec("UPDATE agents SET device_pick = ? WHERE id = 91", runner); err != nil {
		t.Fatal(err)
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "short control", "request_id": "short-control"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.nodeOf() == runner && r.state() == "IDLE" && r.takenIn("short control") == 1 }) {
		t.Fatal("runner did not take in the short control")
	}
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": "short typed notice", "request_id": "short-notice"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.takenIn("short typed notice") == 1 && r.state() == "IDLE" }) {
		t.Fatal("runner did not take in the short typed notice")
	}
	ask := handoff.AskText("/example/handoff.md")
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": ask, "request_id": "handoff-notice"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.takenIn(ask) == 1 && r.state() == "IDLE" }) {
		t.Fatal("runner did not take in the complete handoff notice")
	}
	long := strings.Repeat("long-notice-", 150) + "end-of-notice"
	if _, err := r.c.Master.Call("chat.send", map[string]any{"agent": "typist", "body": long, "request_id": "long-notice"}); err != nil {
		t.Fatal(err)
	}
	if !until(func() bool { return r.takenIn(long) == 1 }) {
		t.Fatal("runner did not take in the complete long notice")
	}
}
