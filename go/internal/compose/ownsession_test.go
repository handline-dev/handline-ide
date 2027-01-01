package compose

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	_ "github.com/handline/handline/go/agentctl/agent/vendors"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// Two agents in one worktree on one account: each finds only the session running in its own pane, never the other's, however much newer
// that one is. The session a restart resumes is the one found here.
func TestAnAgentFindsOnlyTheSessionInItsOwnPane(t *testing.T) {
	p, home := rig(t)
	ft := newFakeTerminals()
	p.LC = &Lifecycle{term: ft.term()}
	child := exec.Command("sleep", "60")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { child.Process.Kill(); child.Wait() })
	mine, theirs := child.Process.Pid, os.Getpid() // theirs is the test process, the parent of mine
	ft.panePid = map[string]int{"%1": mine, "%2": os.Getppid()}
	ft.live = map[string]bool{"%1": true, "%2": true}
	alice, bob := teamtest.Key(t, home, "alice"), teamtest.Key(t, home, "bob")
	wt := t.TempDir()
	config, _ := team.AccountConfigDir(home, teamtest.Account(t, home, "acct"))
	dir := filepath.Join(config, "sessions")
	os.MkdirAll(dir, 0o755)
	for _, s := range []struct {
		pid     int
		sid     string
		updated int
	}{{mine, "alice-session", 1}, {theirs, "bob-session", 9}} {
		os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", s.pid)),
			[]byte(fmt.Sprintf(`{"pid":%d,"sessionId":%q,"cwd":%q,"status":"idle","updatedAt":%d}`, s.pid, s.sid, wt, s.updated)), 0o644)
	}
	p.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree, account, terminal) VALUES(?, 'IDLE', 1, ?, 'acct', '%1'), "+
		"(?, 'IDLE', 1, ?, 'acct', '%2')", alice, wt, bob, wt)
	if rec, _, found := p.terminalSession(alice, nil); found != sessionFound || rec.SessionID != "alice-session" {
		t.Fatalf("alice found %q (%v): another agent's session, sharing her worktree", rec.SessionID, found)
	}
	if rec, _, found := p.terminalSession(bob, nil); found != sessionFound || rec.SessionID != "bob-session" {
		t.Fatalf("bob found %q (%v)", rec.SessionID, found)
	}
	if all := p.terminalSessions(); all[alice] != mine || all[bob] != theirs { // the pass over all agents reads the same
		t.Fatalf("all sessions %v", all)
	}
	// Whose a session is cannot be told (the host names no pane process): in a shared worktree that is unknown, never the newest there.
	ft.panePid = map[string]int{}
	if rec, _, found := p.terminalSession(alice, nil); found != sessionUnknown {
		t.Fatalf("with no pane to tell by, alice found %q (%v)", rec.SessionID, found)
	}
	if pid, ok := p.terminalSessions()[alice]; ok {
		t.Fatalf("with no pane to tell by, the pass found %d for alice", pid)
	}
	// Alone in its worktree, the worktree still decides.
	p.db.Exec("UPDATE agent_state SET worktree = ? WHERE agent = ?", t.TempDir(), bob)
	if rec, _, found := p.terminalSession(alice, nil); found != sessionFound || rec.SessionID != "bob-session" {
		t.Fatalf("alone in its worktree: %q (%v)", rec.SessionID, found)
	}
	if all := p.terminalSessions(); all[alice] != theirs {
		t.Fatalf("alone in its worktree, the pass found %v", all)
	}
}

// A codex terminal agent is found by the record its hooks keep in the codex account's own folder for them (hl hook), not in Claude
// Code's sessions folder, and a record whose process is gone is no session.
func TestACodexSessionIsFoundByTheRecordItsHooksKeep(t *testing.T) {
	p, home := rig(t)
	ft := newFakeTerminals()
	ft.live = map[string]bool{"%1": true}
	ft.panePid = map[string]int{"%1": os.Getpid()}
	p.LC = &Lifecycle{term: ft.term()}
	agent := teamtest.Key(t, home, "alice")
	acct := teamtest.Account(t, home, "cx")
	if err := os.MkdirAll(paths.AccountDir(home, acct), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.AccountDir(home, acct), "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	config, _ := team.AccountConfigDir(home, acct)
	wt := t.TempDir()
	if _, err := p.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree, account, terminal) VALUES(?, 'IDLE', 1, ?, ?, '%1')",
		agent, wt, acct); err != nil {
		t.Fatal(err)
	}
	put := func(folder string, pid int) {
		dir := filepath.Join(config, folder)
		rec := fmt.Sprintf(`{"sessionId":"codex-session","cwd":%q,"status":"busy","updatedAt":1000}`, wt)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(rec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("sessions", os.Getpid()) // codex's own sessions folder is its rollouts: nothing there is a record
	if _, _, found := p.terminalSession(agent, nil); found != sessionNone {
		t.Fatalf("a file in codex's own sessions folder was taken as the session: %v", found)
	}
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatal(err)
	}
	put("handline-sessions", dead.Process.Pid)
	if _, _, found := p.terminalSession(agent, nil); found != sessionNone {
		t.Fatalf("a record whose process is gone was taken as the session: %v", found)
	}
	put("handline-sessions", os.Getpid())
	if rec, got, found := p.terminalSession(agent, nil); found != sessionFound || rec.SessionID != "codex-session" || rec.Status != "busy" || got != acct {
		t.Fatalf("the codex session: %+v on %q (%v)", rec, got, found)
	}
	if st := (controls{p: p, lc: p.LC}).stoppedStatus(agent, lifecycle.SessionStatus{}); st.SessionID != "codex-session" {
		t.Fatalf("stale status did not use the live session: %+v", st)
	}
	if _, err := db.AddEventAt(p.db, 1, agent, "StopFailure", db.KV{K: "session_id", V: "codex-session"}); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "busy" {
		t.Fatalf("same second: %+v", rec)
	}
	if _, err := db.AddEventAt(p.db, 2, agent, "StopFailure", db.KV{K: "session_id", V: "another-session"}); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "busy" {
		t.Fatalf("another session: %+v", rec)
	}
	if _, err := db.AddEventAt(p.db, 3, agent, "StopFailure", db.KV{K: "session_id", V: "codex-session"}, db.KV{K: "may_pass", V: true}); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "busy" {
		t.Fatalf("retryable failure: %+v", rec)
	}
	if _, err := db.AddEventAt(p.db, 3, agent, "StopFailure", db.KV{K: "session_id", V: "codex-session"}); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "idle" {
		t.Fatalf("failed turn: %+v", rec)
	}
	if _, err := db.AddEventAt(p.db, 2, agent, "StopFailure", db.KV{K: "session_id", V: "another-session"}); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "idle" {
		t.Fatalf("late older failure: %+v", rec)
	}
	file := filepath.Join(config, "handline-sessions", fmt.Sprintf("%d.json", os.Getpid()))
	newPrompt := fmt.Sprintf(`{"sessionId":"codex-session","cwd":%q,"status":"busy","updatedAt":3001}`, wt)
	if err := os.WriteFile(file, []byte(newPrompt), 0o644); err != nil {
		t.Fatal(err)
	}
	if rec, _, _ := p.terminalSession(agent, nil); rec.Status != "busy" {
		t.Fatalf("new prompt: %+v", rec)
	}
}

func TestClaudeSessionStatusIsNotChangedByAFailedTurnEvent(t *testing.T) {
	p, home := rig(t)
	ft := newFakeTerminals()
	ft.live = map[string]bool{"%1": true}
	p.LC = &Lifecycle{term: ft.term()}
	agent := teamtest.Key(t, home, "alice")
	acct := teamtest.Account(t, home, "claude-test")
	config, err := team.AccountConfigDir(home, acct)
	if err != nil {
		t.Fatal(err)
	}
	worktree := t.TempDir()
	if _, err := p.db.Exec("INSERT INTO agent_state(agent,state,updated,worktree,account,terminal) VALUES(?,'IDLE',1,?,?,'%1')", agent, worktree, acct); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	record := fmt.Sprintf(`{"sessionId":"session","cwd":%q,"status":"busy","updatedAt":1000}`, worktree)
	if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", os.Getpid())), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(p.db, 2, agent, "StopFailure", db.KV{K: "session_id", V: "session"}); err != nil {
		t.Fatal(err)
	}
	if rec, _, found := p.terminalSession(agent, nil); found != sessionFound || rec.Status != "busy" {
		t.Fatalf("record=%+v found=%v", rec, found)
	}
	p.turns = &turns.Tracker{}
	p.turns.Hook(agent, "UserPromptSubmit", map[string]any{}, 1)
	p.turns.Hook(agent, "StopFailure", map[string]any{"error": "authentication_failed"}, 2)
	if got := p.agentState(agent); got != verdict.IdleBackgroundUnknown {
		t.Fatalf("failed Claude turn reads as %v", got)
	}
}
