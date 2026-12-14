package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

type fakeTerm struct {
	typed, closed []string
	respawns      int
}

func (f *fakeTerm) CreateTerminal(command, cwd, title, agent string) (string, string) {
	if command != "" {
		f.typed = append(f.typed, command)
	}
	return "%1", ""
}
func (f *fakeTerm) CloseTerminal(h string, _ bool) (bool, string) {
	f.closed = append(f.closed, h)
	return true, ""
}
func (f *fakeTerm) Send(h, text string, enter bool) (bool, string) {
	f.typed = append(f.typed, text)
	return true, ""
}
func (f *fakeTerm) ReadScreen(h string, n int) *term.Screen {
	return &term.Screen{Tail: []string{"$ " + h}}
}
func (f *fakeTerm) RespawnTerminal(string) (bool, string) { f.respawns++; return true, "" }
func (f *fakeTerm) ListTerminals() map[string]bool        { return map[string]bool{"%1": true} }
func (f *fakeTerm) PanePid(string) int                    { return 4242 + f.respawns } // a respawned pane runs a new shell

type fakeTokens struct{ kept map[string]int }

func (f *fakeTokens) Record(agent string, pid int) bool { f.kept[agent] = pid; return true }
func (f *fakeTokens) Forget(agent string, pid int) bool { delete(f.kept, agent); return true }

type fakeAuth struct{}

func (fakeAuth) AgentOf(int) string       { return "" }
func (fakeAuth) SessionsReadable() error  { return nil }
func (fakeAuth) FounderKeyOK(string) bool { return false }

// The master's calls reach the terminal host; an open records the session as the agent's and keeps it in runner.json; a stop
// forgets it. An agent calling a runner.* method on the local socket is refused: those are the master's, on the link.
func TestTheMastersCallsReachTheTerminalAndOnlyOverTheLink(t *testing.T) {
	home := t.TempDir()
	tm, tok := &fakeTerm{}, &fakeTokens{kept: map[string]int{}}
	r, err := Start(Config{Home: home, Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"})
	if err != nil || got.(map[string]any)["handle"] != "%1" || tok.kept["bob"] != 4242 {
		t.Fatalf("open: %v %v %v", got, err, tok.kept)
	}
	if b, _ := os.ReadFile(StateFile(home)); !strings.Contains(string(b), `"bob":{"handle":"%1","pid":4242,"folder":"`+home+`"}`) {
		t.Fatalf("runner.json: %s", b)
	}
	if _, err := r.serve("runner.keys", map[string]any{"handle": "%1", "keys": "ls", "enter": true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.serve("runner.screen", map[string]any{"handle": "%1"}); got.(map[string]any)["rows"].([]string)[0] != "$ %1" {
		t.Fatalf("screen: %v", got)
	}
	if got, _ := r.serve("runner.terminals", nil); len(got.(map[string]any)["handles"].([]string)) != 1 {
		t.Fatalf("terminals: %v", got)
	}
	// A respawn ends the session's shell: the new one is the agent's session in its place, with the GitHub its launch named.
	r.mu.Lock()
	s := r.sessions["bob"]
	s.GitHub = "/gh"
	r.sessions["bob"] = s
	r.mu.Unlock()
	if _, err := r.serve("runner.respawn", map[string]any{"handle": "%1"}); err != nil || tok.kept["bob"] != 4243 {
		t.Fatalf("respawn: %v %v", err, tok.kept)
	}
	if b, _ := os.ReadFile(StateFile(home)); !strings.Contains(string(b), `"pid":4243`) || !strings.Contains(string(b), `"github":"/gh"`) {
		t.Fatalf("runner.json after respawn: %s", b)
	}
	if _, err := r.serve("runner.respawn", map[string]any{"handle": "%9"}); err == nil {
		t.Fatal("a terminal the runner did not open was respawned")
	}
	if _, err := r.serve("runner.stop", map[string]any{"agent": "bob", "handle": "%1"}); err != nil || len(tok.kept) != 0 || len(tm.closed) != 1 {
		t.Fatalf("stop: %v %v %v", err, tok.kept, tm.closed)
	}
	if strings.Join(tm.typed, ",") != "claude,ls" {
		t.Fatalf("typed: %v", tm.typed)
	}
	_, err = r.Local().Dispatch(r.Local().AgentCaller("bob"), "hl", "", "runner.terminal.open", map[string]any{"agent": "bob", "folder": home})
	if e, ok := err.(*rpc.Error); !ok || e.Data["gate"] != "link" {
		t.Fatalf("an agent opened a terminal itself: %v", err)
	}
	_, err = r.Local().Dispatch(r.Local().AgentCaller("bob"), "hl", "", "say", nil)
	if e, ok := err.(*rpc.Error); !ok || e.Data["gate"] != "master" {
		t.Fatalf("a call with no link to the master: %v", err)
	}
}

// orderTerm notes whether the agent's pane was already recorded when the launch was typed.
type orderTerm struct {
	*fakeTerm
	tok              *fakeTokens
	recordedAtLaunch bool
}

func (o *orderTerm) Send(h, text string, enter bool) (bool, string) {
	if text == "hl launch bob" {
		o.recordedAtLaunch = o.tok.kept["bob"] != 0
	}
	return o.fakeTerm.Send(h, text, enter)
}

// The launch's first call here must find its pane already the agent's, however busy the machine: the pane is recorded before the launch
// is typed into it.
func TestARunnersPaneIsTheAgentsBeforeItsLaunchIsTyped(t *testing.T) {
	home := t.TempDir()
	tok := &fakeTokens{kept: map[string]int{}}
	tm := &orderTerm{fakeTerm: &fakeTerm{}, tok: tok}
	r, err := Start(Config{Home: home, Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "hl launch bob"}); err != nil {
		t.Fatal(err)
	}
	if !tm.recordedAtLaunch || strings.Join(tm.typed, ",") != "hl launch bob" {
		t.Fatalf("recorded when typed: %v; typed %v", tm.recordedAtLaunch, tm.typed)
	}
}

// A lent machine's heartbeat counts its cores, so the master can turn its load into a CPU percent.
func TestAHeartbeatCarriesTheMachinesCores(t *testing.T) {
	r, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	load, _ := r.Beat()["load"].(map[string]any)
	if cores, _ := load["cores"].(float64); cores < 1 {
		t.Fatalf("load %v", load)
	}
	_, cpu := load["cpu_pct"]
	_, agents := load["agents_cpu_pct"]
	if cpu || agents { // no CPU reading before the sampler has two samples: absent, not 0
		t.Fatalf("a CPU figure with no reading: %v", load)
	}
}

// A runner whose logins are another home's names that home's logged-in account folders, its own having none, and reads that home's
// board only through a read-only handle: a board it would otherwise migrate is left as it was.
func TestARunnerNamesTheLoginsOfItsAccountsHomeAndLeavesItsBoardAlone(t *testing.T) {
	logins := t.TempDir()
	cfg := filepath.Join(logins, "accounts", "c1", ".claude")
	if os.MkdirAll(cfg, 0o755) != nil || os.WriteFile(filepath.Join(cfg, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"a@example.com"}}`), 0o644) != nil ||
		os.WriteFile(filepath.Join(logins, "db.sqlite"), nil, 0o644) != nil {
		t.Fatal("could not write the accounts home")
	}
	r, err := Start(Config{Home: t.TempDir(), AccountsHome: logins, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	got, _ := json.Marshal(r.Beat()["accounts"])
	if want := `[{"dir":"accounts/c1/.claude","email":"a@example.com","name":"c1"}]`; string(got) != want {
		t.Fatalf("accounts %s, want %s", got, want)
	}
	if st, err := os.Stat(filepath.Join(logins, "db.sqlite")); err != nil || st.Size() != 0 {
		t.Fatalf("the accounts home's board was written: %v %v", st, err)
	}
}

// A runner its master no longer knows ends the sessions it holds, and its removed mark names the worktree whose work it could not push.
func TestARemovedRunnerEndsItsSessions(t *testing.T) {
	isolate(t)
	t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
	home, repo := t.TempDir(), t.TempDir()
	gitT(t, "init", "-q", repo)
	gitT(t, "-C", repo, "commit", "-q", "--allow-empty", "-m", "first")
	gitT(t, "-C", repo, "remote", "add", "origin", filepath.Join(t.TempDir(), "gone"))
	if err := os.WriteFile(filepath.Join(repo, "work.txt"), []byte("unpushed"), 0o600); err != nil {
		t.Fatal(err)
	}
	tm, tok := &fakeTerm{}, &fakeTokens{kept: map[string]int{}}
	r, err := Start(Config{Home: home, Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": repo, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	r.retire("master.test:7443")
	if r.holds("bob") || len(tm.closed) != 1 {
		t.Fatalf("the session stays: closed %v", tm.closed)
	}
	raw, ok := protected.New(home).Get("master", "removed")
	var m joined.Removed
	if !ok || json.Unmarshal([]byte(raw), &m) != nil || m.Master != "master.test:7443" || len(m.Kept) != 1 || m.Kept[0] != repo {
		t.Fatalf("removed mark: %q", raw)
	}
}

// A codex rollout under an account's folder is read as that account's: by its folder on a lent machine, and through the accounts
// table on a home that keeps one, whose folders are not the accounts' names.
func TestARunnerReadsTheWallOfACodexRolloutUnderAnAccountsFolder(t *testing.T) {
	wall, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	place := func(home, folder string) string {
		t.Helper()
		dir := filepath.Join(paths.AccountsDir(home), folder)
		rollout := filepath.Join(dir, "codex", "sessions", "2026", "12", "14", "rollout-1.jsonl")
		if err := os.MkdirAll(filepath.Dir(rollout), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte("codex\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rollout, wall, 0o600); err != nil {
			t.Fatal(err)
		}
		return rollout
	}
	lent := t.TempDir()
	kept := t.TempDir()
	d, err := storetest.OpenAt(t, paths.DBFile(kept))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec("INSERT INTO accounts(id, name, owner, created_at, folder) VALUES(4, 'cx', 'p1', 0, '9f3e0b')"); err != nil {
		t.Fatal(err)
	}
	for home, rollout := range map[string]string{lent: place(lent, "cx"), kept: place(kept, "9f3e0b")} {
		if _, ok := (runnerLimits{team.HooklessLimits{Home: home}}).LimitStop("", rollout); !ok {
			t.Errorf("%s: the wall in %s not read", home, rollout)
		}
	}
	if _, ok := (runnerLimits{team.HooklessLimits{Home: lent}}).LimitStop("", filepath.Join(lent, "elsewhere", "rollout-1.jsonl")); ok {
		t.Error("a rollout under no account read as a wall")
	}
}
