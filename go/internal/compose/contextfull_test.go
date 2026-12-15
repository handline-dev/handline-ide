package compose

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/handoff"
)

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
	at := func(limit int) func(string, string) int { return func(string, string) int { return limit } }
	for _, c := range []struct {
		name    string
		session string
		limit   func(string, string) int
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
