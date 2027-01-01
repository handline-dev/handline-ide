package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// A codex session's hooks keep its record whole: its start writes the cwd and session id and drops records of sessions gone, a prompt
// makes it busy, a stop idle, each with its time, and the ids it was given stay when a later event names none.
func TestACodexSessionsHooksKeepItsRecord(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "handline-sessions")
	gone := exec.Command("true")
	if err := gone.Run(); err != nil {
		t.Fatal(err)
	}
	stale := filepath.Join(dir, strconv.Itoa(gone.Process.Pid)+".json")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	pid := os.Getpid()
	read := func() map[string]any {
		var rec map[string]any
		b, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(pid)+".json"))
		if err != nil || json.Unmarshal(b, &rec) != nil {
			t.Fatalf("the record: %s %v", b, err)
		}
		return rec
	}
	at := time.UnixMilli(1000)
	if err := keepCodexSession(dir, pid, "SessionStart", map[string]any{"cwd": "/w", "session_id": "s1"}, at); err != nil {
		t.Fatal(err)
	}
	if rec := read(); rec["cwd"] != "/w" || rec["sessionId"] != "s1" || rec["status"] != "idle" || rec["updatedAt"] != 1000.0 {
		t.Fatalf("after its start: %v", rec)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("the record of a session gone stayed")
	}
	if err := keepCodexSession(dir, pid, "UserPromptSubmit", map[string]any{"session_id": "s1"}, time.UnixMilli(2000)); err != nil {
		t.Fatal(err)
	}
	if rec := read(); rec["status"] != "busy" || rec["cwd"] != "/w" || rec["updatedAt"] != 2000.0 {
		t.Fatalf("after a prompt: %v", rec)
	}
	if err := keepCodexSession(dir, pid, "Stop", nil, time.UnixMilli(3000)); err != nil {
		t.Fatal(err)
	}
	if rec := read(); rec["status"] != "idle" || rec["sessionId"] != "s1" || rec["updatedAt"] != 3000.0 {
		t.Fatalf("after a stop: %v", rec)
	}
	if err := keepCodexSession(dir, pid, "UserPromptSubmit", nil, time.UnixMilli(4000)); err != nil {
		t.Fatal(err)
	}
	if err := keepCodexSession(dir, pid, "StopFailure", nil, time.UnixMilli(5000)); err != nil {
		t.Fatal(err)
	}
	if got := read(); got["status"] != "idle" || got["updatedAt"] != 5000.0 {
		t.Fatalf("failed turn: %+v", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Fatalf("half-written files left: %v", left)
	}
}

// The codex pid is the nearest ancestor that is codex, through a shell it starts hooks with; with none, there is no codex session.
func TestTheCodexPidIsTheNearestCodexAncestor(t *testing.T) {
	table := map[int]struct {
		ppid int
		exe  string
	}{
		40: {30, "/bin/sh"},
		30: {20, "/opt/homebrew/lib/node_modules/@openai/codex/vendor/aarch64-apple-darwin/codex/codex"},
		20: {10, "node"},
		10: {1, "/bin/zsh"},
	}
	parent := func(pid int) (int, string, bool) {
		p, ok := table[pid]
		return p.ppid, p.exe, ok
	}
	if got := ancestorNamed(40, "codex", parent); got != 30 {
		t.Fatalf("codex pid %d, want 30", got)
	}
	if got := ancestorNamed(20, "codex", parent); got != 0 {
		t.Fatalf("under no codex: %d", got)
	}
}
