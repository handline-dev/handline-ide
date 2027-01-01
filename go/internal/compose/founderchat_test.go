package compose

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/lock"
)

// The founder's words are typed even while a person or device holds the input (the founder's own app takes it with a click), but never at
// a shell.
func TestTheFoundersWordsAreTypedAtAHeldTerminalButNotAtAShell(t *testing.T) {
	tr := &turns.Tracker{Agent: func(string) string { return "alice" }}
	p, _ := rigWith(t, func(c *Config) { c.Turns = tr })
	ft := newFakeTerminals()
	idle := []string{strings.Repeat("─", 40), "│ > │", strings.Repeat("─", 40), "  ? for shortcuts"}
	ft.screen = idle
	p.LC = &Lifecycle{term: ft.term()}
	_ = sessionstate.Terminal(p.db, "alice", "%1", t.TempDir())
	tr.Hook("alice", "UserPromptSubmit", map[string]any{}, time.Now().Unix())
	tr.Hook("alice", "Stop", map[string]any{}, time.Now().Unix())
	if why := p.typeable("alice"); why != "" {
		t.Fatalf("an idle session: %q", why)
	}
	held := lock.TakeTerminal(p.home, "alice")
	if held == nil {
		t.Fatal("could not hold terminal")
	}
	err := p.typeIn("alice", "Carry on")
	held.Release()
	if !errors.Is(err, delivery.ErrNotWritten) || len(ft.sent) != 0 {
		t.Fatalf("terminal lock refusal: %v, %v", err, ft.sent)
	}
	now := time.Now().Unix()
	p.db.Exec("INSERT INTO input_holders(agent, kind, name, since, last_typed) VALUES('alice', 'person', 'phone', ?, ?)", now, now)
	if why := p.typeable("alice"); why != "" {
		t.Fatalf("a held terminal is not typed at: %q", why)
	}
	const bracketedPaste, requireEmpty = false, true
	ft.screen = []string{idle[0], "❯ ", idle[2]}
	if err := p.typeMessage("alice", "Carry on", bracketedPaste, requireEmpty); err == nil || len(ft.sent) != 0 {
		t.Fatalf("automated typing reached held input: %v, %v", err, ft.sent)
	}
	p.db.Exec("DELETE FROM input_holders")
	ft.screen = []string{idle[0], "❯ unfinished draft", idle[2]}
	if err := p.typeMessage("alice", "Carry on", bracketedPaste, requireEmpty); err == nil || len(ft.sent) != 0 {
		t.Fatalf("automated typing submitted a draft: %v, %v", err, ft.sent)
	}
	ft.screen = []string{idle[0], "❯ ", idle[2]}
	if err := p.typeMessage("alice", "Carry on", bracketedPaste, requireEmpty); err != nil || len(ft.sent) != 1 {
		t.Fatalf("automated typing did not reach the empty composer: %v, %v", err, ft.sent)
	}
	ft.screen = []string{"~/work $ "}
	if why := p.typeable("alice"); why == "" {
		t.Fatal("a shell prompt is typed at")
	}
}

func TestTypingToCodexAfterRestartUsesTheRecordedTurn(t *testing.T) {
	p, terminals, worktree := termTickRig(t)
	terminals.screen = []string{strings.Repeat("─", 40), "│ > │", strings.Repeat("─", 40), "  ? for shortcuts"}
	account := teamtest.Account(t, p.home, "a1")
	if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, p.home, "a1"), "vendor"), []byte(codex.Vendor), 0o644); err != nil {
		t.Fatal(err)
	}
	config, err := team.AccountConfigDir(p.home, account)
	if err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(config, team.SessionRecordsDir(codex.Vendor))
	if err := os.MkdirAll(records, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(records, fmt.Sprintf("%d.json", os.Getpid()))
	for _, status := range []string{"idle", "busy", "waiting"} {
		record := fmt.Sprintf(`{"sessionId":"session","cwd":%q,"status":%q}`, worktree, status)
		if err := os.WriteFile(path, []byte(record), 0o644); err != nil {
			t.Fatal(err)
		}
		if why := p.typeable(teamtest.Key(t, p.home, "bob")); (why == "") != (status != "waiting") {
			t.Fatalf("%s: %q", status, why)
		}
	}
}

// While the session's process is watched its hooks say it runs, so an exit banner left on its screen does not stop the typing; the screen
// is read only when the hooks do not know.
func TestTheHooksNotTheScreenSayASessionRuns(t *testing.T) {
	for _, watched := range []bool{true, false} {
		tr := &turns.Tracker{Agent: func(string) string { return "alice" }}
		if watched {
			tr.OnEnd(func(string) int { return os.Getpid() }, nil)
		}
		p, _ := rigWith(t, func(c *Config) { c.Turns = tr })
		ft := newFakeTerminals()
		ft.screen = []string{strings.Repeat("─", 40), "│ > │", strings.Repeat("─", 40), "  ? for shortcuts", "Resume this session with claude --resume x"}
		tm := ft.term()
		tm.Turns = tr
		p.LC = &Lifecycle{term: tm}
		_ = sessionstate.Terminal(p.db, "alice", "%1", t.TempDir())
		tr.Hook("alice", "Stop", map[string]any{}, time.Now().Unix())
		if why := p.typeable("alice"); (why == "") != watched {
			t.Fatalf("watched %v: %q", watched, why)
		}
	}
}
