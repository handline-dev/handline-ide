package compose

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

func TestATerminalAgentIsDeliveredThroughThePeerInbox(t *testing.T) {
	home := t.TempDir()
	teamtest.Set(t, home, "term", "mode", "auto")
	p := New(Config{Home: home})
	port := p.agentsPort()
	if !port.Structured("term") || !port.Structured("no-such-agent") {
		t.Fatal("a terminal agent, and one with no row, is delivered by a send path")
	}
	// term goes to the peer port: it has no record to find, so nothing is written
	if _, err := port.Send("term", "op", "hi", delivery.Now); err == nil {
		t.Fatal("a peer agent with no session")
	}
	if port.Live("term") {
		t.Fatal("live")
	}
}

// peerHome is a home with account "acct", and agent "term" recorded in worktree with a live session record in that directory.
func peerHome(t *testing.T, worktree, cwd string) (home string, d *sql.DB) {
	t.Helper()
	home = t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	config, err := team.AccountConfigDir(home, teamtest.Account(t, home, "acct"))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(config, "sessions")
	os.MkdirAll(dir, 0o755)
	pid := os.Getpid() // alive
	rec := fmt.Sprintf(`{"pid":%d,"sessionId":"s1","cwd":%q,"version":"2.1.296","peerProtocol":1,"messagingSocketPath":"/tmp/x.sock","status":"idle","updatedAt":1}`, pid, cwd)
	os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(rec), 0o644)
	os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.k.key", pid)), []byte("secret\n"), 0o600)
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, worktree, account, terminal) VALUES('term', 'running', 1, ?, 'acct', '%7')", worktree); err != nil {
		t.Fatal(err)
	}
	return home, d
}

func TestASessionIsFoundForAWorktreeRecordedAsRepoAndPath(t *testing.T) {
	work := t.TempDir()
	for _, recorded := range []string{work, "/some/repo::" + work} {
		home, d := peerHome(t, recorded, work)
		s, err := findSession(home, d, "term", noPane)
		if err != nil || s.Cwd != work {
			t.Fatalf("%q: %v %v", recorded, s, err)
		}
	}
	home, d := peerHome(t, "/some/repo::/gone/away", work)
	if _, err := findSession(home, d, "term", noPane); err == nil {
		t.Fatal("a worktree that is gone has no session")
	}
}

func noPane(string) int { return 0 }

// Agents that share a worktree and an account each find only the session in their own pane, and a closed one finds none.
func TestASessionInTheSameWorktreeIsAnotherAgentsUnlessItRunsInThisAgentsPane(t *testing.T) {
	work := t.TempDir()
	home, d := peerHome(t, work, work)
	own := func(handle string) int {
		if handle == "%7" {
			return os.Getpid() // the session record's process
		}
		return 0
	}
	if s, err := findSession(home, d, "term", own); err != nil || s.PID != os.Getpid() {
		t.Fatalf("its own pane: %v %v", s, err)
	}
	other := func(string) int { return 1 << 30 } // a pane whose process the session does not run under
	if _, err := findSession(home, d, "term", other); err == nil {
		t.Fatal("a session outside the agent's pane is another agent's")
	}
	if _, err := d.Exec("UPDATE agent_state SET terminal = NULL WHERE agent = 'term'"); err != nil {
		t.Fatal(err)
	}
	if _, err := findSession(home, d, "term", own); err == nil {
		t.Fatal("an agent with no terminal has no session")
	}
}

// A session on a runner is asked of its terminal, not of a folder on this disk, and a restart there resumes the id its hook named.
func TestASessionOnARunnerIsLiveWhenItsTerminalDrawsItAndItsFolderIsNotHere(t *testing.T) {
	home, d := peerHome(t, "/runner-only/folder", "/runner-only/folder")
	if _, err := d.Exec("UPDATE agent_state SET terminal = 'air:%3'"); err != nil {
		t.Fatal(err)
	}
	if _, err := agentPlace(home, d, "term", noPane, nil); err == nil {
		t.Fatal("with no terminal to ask, a runner's session is not live")
	}
	if _, err := agentPlace(home, d, "term", noPane, func(string) bool { return false }); err == nil {
		t.Fatal("a terminal that draws no session")
	}
	pl, err := agentPlace(home, d, "term", noPane, func(h string) bool { return h == "air:%3" })
	if err != nil || !pl.Elsewhere() {
		t.Fatalf("%+v %v", pl, err)
	}
	mark, _ := pl.Hooks.Mark()
	if _, err := d.Exec("INSERT INTO events(ts, agent, account, kind, payload) VALUES(1, 'term', 'acct', 'UserPromptSubmit', '{\"prompt_length\":7}')"); err != nil {
		t.Fatal(err)
	}
	if got, err := pl.Hooks.After(mark); err != nil || len(got) != 1 || got[0].Length != 7 || got[0].ID <= mark {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := d.Exec("INSERT INTO events(ts, agent, account, kind, payload) VALUES(2, 'term', 'acct', 'SessionStart', '{\"session_id\":\"abc\"}')"); err != nil {
		t.Fatal(err)
	}
	if got := lifecycle.RunnerSessionID(d, "term"); got != "abc" {
		t.Fatalf("session id %q", got)
	}
}
