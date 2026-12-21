package compose

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/handoff"
)

func TestCodexRolloutContextFeedsTheLiveAndClosedSessionLimits(t *testing.T) {
	home := t.TempDir()
	account := teamtest.AccountDir(t, home, "alpha")
	day := filepath.Join(account, ".codex", "sessions", "2026", "12", "21")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(account, "vendor"), []byte("codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(day, "rollout-2026-12-21T10-01-01-context-session.jsonl")
	rollout := `{"type":"turn_context","payload":{"model":"gpt-6.2-sol"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"total_tokens":155040},"model_context_window":258400}}}
`
	if err := os.WriteFile(path, []byte(rollout), 0o644); err != nil {
		t.Fatal(err)
	}
	database := teamtest.DB(t, home)
	context := tickUsage{roster: &team.Roster{Home: home, DB: database}}
	status := tick.Status{SessionID: "context-session", TranscriptPath: path}
	context.fillFromSession("agent", "alpha", &status)
	if status.ModelID != "gpt-6.2-sol" || status.TrustedCtxUsed == nil || *status.TrustedCtxUsed != 155_040 ||
		status.TrustedCtxPct == nil || *status.TrustedCtxPct != 60 ||
		context.ContextLimit("agent", status.ModelID, status.ContextWindow) != 155_040 {
		t.Fatalf("status at the window's context limit: %+v", status)
	}
	port := &handoffPort{env: &handoff.Env{Home: home}, limit: context.ContextLimit}
	if !port.ContextFull(database, "agent", "context-session") {
		t.Fatal("closed session at its Codex window threshold must start fresh")
	}
}

// A closed session is full when its last reply held at least the agent's context limit; an unreadable session, a limit of 0 or no
// limit at all is never full.
func TestAClosedSessionIsFullAtTheAgentsContextLimit(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(teamtest.AccountDir(t, home, "alpha"), ".claude", "projects", "-proj")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	reply := `{"type":"assistant","message":{"model":"m","usage":{"input_tokens":60,"cache_read_input_tokens":30,"cache_creation_input_tokens":10}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "sess-1.jsonl"), []byte(reply), 0o644); err != nil { // 100 tokens
		t.Fatal(err)
	}
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	at := func(limit int) func(string, string, int64) int {
		return func(string, string, int64) int { return limit }
	}
	for _, c := range []struct {
		name    string
		session string
		limit   func(string, string, int64) int
		want    bool
	}{
		{"at the limit", "sess-1", at(100), true},
		{"over the limit", "sess-1", at(99), true},
		{"under the limit", "sess-1", at(101), false},
		{"a limit of 0", "sess-1", at(0), false},
		{"no limit", "sess-1", nil, false},
		{"no transcript", "sess-2", at(1), false},
	} {
		h := &handoffPort{env: &handoff.Env{Home: home}, limit: c.limit}
		if got := h.ContextFull(d, "a", c.session); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// A moved session has a copy under each account it ran on: its size is read from the one under the account it runs on now, else from
// the newest, never from a stale copy an account name happens to sort first.
func TestASessionsContextIsReadFromTheCopyItIsWritingNotAStaleOne(t *testing.T) {
	home := t.TempDir()
	write := func(acct, line string, age time.Duration) {
		dir := filepath.Join(teamtest.AccountDir(t, home, acct), ".claude", "projects", "-proj")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "sess.jsonl")
		if err := os.WriteFile(p, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("alpha", reply("m", 50_000), 12*time.Hour) // the copy a move left behind
	// A wall: Claude Code's own limit reply, all zeros, ends the transcript. The size is the reply before it, so a move does not resume
	// a conversation too big to read again on another account.
	wall := `{"type":"assistant","isApiErrorMessage":true,"message":{"model":"<synthetic>","usage":{"input_tokens":0}}}`
	write("beta", reply("m", 285_000)+"\n"+wall, 0)
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	h := &handoffPort{env: &handoff.Env{Home: home}}
	if used, ok := h.ContextUsed(d, "a", "sess"); !ok || used != 285_000 || used < lifecycle.ResumeMaxContext {
		t.Fatalf("no account recorded, the newest copy: %d %v", used, ok)
	}
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, account) VALUES('a', 'IDLE', 0, 'alpha')"); err != nil {
		t.Fatal(err)
	}
	if used, ok := h.ContextUsed(d, "a", "sess"); !ok || used != 50_000 {
		t.Fatalf("the copy under the account it runs on: %d %v", used, ok)
	}
}
