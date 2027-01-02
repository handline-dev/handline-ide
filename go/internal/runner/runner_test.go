package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

type fakeTerm struct {
	typed, closed []string
	respawns      int
	failClose     bool
}

func (f *fakeTerm) CreateTerminal(command, cwd, title, agent string) (string, string) {
	if command != "" {
		f.typed = append(f.typed, command)
	}
	return "%1", ""
}
func (f *fakeTerm) CloseTerminal(h string, _ bool) (bool, string) {
	if f.failClose {
		return false, "busy"
	}
	f.closed = append(f.closed, h)
	return true, ""
}
func (f *fakeTerm) Send(h, text string, enter bool) (bool, string) {
	f.typed = append(f.typed, text)
	return true, ""
}
func (f *fakeTerm) Paste(handle, text string) (bool, string) {
	f.typed = append(f.typed, "paste "+handle+" "+text)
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
	if _, err := r.serve("runner.keys", map[string]any{"handle": "%1", "keys": "a message", "enter": true, "paste": true}); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.serve("runner.screen", map[string]any{"handle": "%1"}); got.(map[string]any)["rows"].([]string)[0] != "$ %1" {
		t.Fatalf("screen: %v", got)
	}
	if got, _ := r.serve("runner.terminals", nil); len(got.(map[string]any)["handles"].([]string)) != 1 {
		t.Fatalf("terminals: %v", got)
	}
	// A respawn ends the session's shell: the new one is the agent's session in its place, with the memory its launch named.
	r.mu.Lock()
	s := r.sessions["bob"]
	s.Memory = "agents/bob/memory"
	r.sessions["bob"] = s
	r.mu.Unlock()
	if _, err := r.serve("runner.respawn", map[string]any{"handle": "%1"}); err != nil || tok.kept["bob"] != 4243 {
		t.Fatalf("respawn: %v %v", err, tok.kept)
	}
	if b, _ := os.ReadFile(StateFile(home)); !strings.Contains(string(b), `"pid":4243`) || !strings.Contains(string(b), `"memory":"agents/bob/memory"`) {
		t.Fatalf("runner.json after respawn: %s", b)
	}
	if _, err := r.serve("runner.respawn", map[string]any{"handle": "%9"}); err == nil {
		t.Fatal("a terminal the runner did not open was respawned")
	}
	if _, err := r.serve("runner.stop", map[string]any{"agent": "bob", "handle": "%1"}); err != nil || len(tok.kept) != 0 || len(tm.closed) != 1 {
		t.Fatalf("stop: %v %v %v", err, tok.kept, tm.closed)
	}
	if strings.Join(tm.typed, ",") != "claude,ls,paste %1 a message" {
		t.Fatalf("typed: %v", tm.typed)
	}
	_, err = r.local.Dispatch(r.local.AgentCaller("bob"), "hl", "", "runner.terminal.open", map[string]any{"agent": "bob", "folder": home})
	if e, ok := err.(*rpc.Error); !ok || e.Data["gate"] != "link" {
		t.Fatalf("an agent opened a terminal itself: %v", err)
	}
	_, err = r.local.Dispatch(r.local.AgentCaller("bob"), "hl", "", "say", nil)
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
	if text == "'/runner bin/hl' launch bob --why 'task'" {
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
	r, err := Start(Config{Home: home, HL: "/runner bin/hl", Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "'/master launch bin/hl' launch bob --why 'task'"}); err != nil {
		t.Fatal(err)
	}
	if !tm.recordedAtLaunch || strings.Join(tm.typed, ",") != "'/runner bin/hl' launch bob --why 'task'" {
		t.Fatalf("recorded when typed: %v; typed %v", tm.recordedAtLaunch, tm.typed)
	}
	got, err := r.serve("runner.keys", map[string]any{"handle": "%1", "keys": launchViaShell + " launch bob --why 'wake'"}) // as a v0.1.903 main computer sends it
	if err != nil || tm.typed[1] != "'/runner bin/hl' launch bob --why 'wake'" {
		t.Fatalf("relaunch: %v (%v), typed %v", got, err, tm.typed)
	}
	ordinary := "echo /master/bin/hl launch bob"
	got, err = r.serve("runner.keys", map[string]any{"handle": "%1", "keys": ordinary})
	if err != nil || tm.typed[2] != ordinary {
		t.Fatalf("ordinary keys: %v (%v), typed %v", got, err, tm.typed)
	}
	message := "'/master launch bin/hl' launch bob --why 'wake'"
	got, err = r.serve("runner.keys", map[string]any{"handle": "%1", "keys": message, "paste": true})
	if err != nil || len(tm.typed) != 4 || tm.typed[3] != "paste %1 "+message {
		t.Fatalf("pasted message: %v (%v), typed %v", got, err, tm.typed)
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
	refusal := rpc.UnpairedError()
	refusal.Data["removed"], refusal.Data["by"], refusal.Data["at"] = true, "Alex", json.Number("1700000000")
	r.retire("master.test:7443", refusal)
	if r.holds("bob") || len(tm.closed) != 1 {
		t.Fatalf("the session stays: closed %v", tm.closed)
	}
	raw, ok := protected.New(home).Get("master", "removed")
	var m joined.Removed
	if !ok || json.Unmarshal([]byte(raw), &m) != nil || m.Master != "master.test:7443" || m.At != 1700000000 || m.By != "Alex" ||
		len(m.Kept) != 1 || m.Kept[0] != repo {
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
	for _, c := range [][2]string{{lent, place(lent, "cx")}, {lent, place(lent, filepath.Join(paths.Unregistered, "cx-5"))}, {kept, place(kept, "9f3e0b")}} {
		if _, ok := (runnerTurns{team.HooklessAccounts{Home: c[0]}}).FailedTurn("", c[1]); !ok {
			t.Errorf("%s: the wall in %s not read", c[0], c[1])
		}
	}
	if _, ok := (runnerTurns{team.HooklessAccounts{Home: lent}}).FailedTurn("", filepath.Join(lent, "elsewhere", "rollout-1.jsonl")); ok {
		t.Error("a rollout under no account read as a wall")
	}
}

// removedHome is a joined home with a session on an unpushed worktree, whose master's name is Blue Harbor; aside names the board its
// join set aside ("" for a home that had none, as the app's home for a cluster beside the Mac's own).
func removedHome(t *testing.T, aside string) (home string, r *Runner, repo string) {
	t.Helper()
	isolate(t)
	t.Setenv("HANDLINE_AGENT", "")
	home, repo = t.TempDir(), t.TempDir()
	gitT(t, "init", "-q", repo)
	gitT(t, "-C", repo, "commit", "-q", "--allow-empty", "-m", "first")
	gitT(t, "-C", repo, "remote", "add", "origin", filepath.Join(t.TempDir(), "gone"))
	if err := os.WriteFile(filepath.Join(repo, "work.txt"), []byte("unpushed"), 0o600); err != nil {
		t.Fatal(err)
	}
	board := joined.OwnBoard
	if aside != "" {
		board = aside
		if err := os.WriteFile(filepath.Join(home, aside), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m := joined.Master{Addrs: []string{"master.test:7443"}, Token: "hld_x", Device: "dev_1"}
	if joined.KeepBoard(home, board) != nil || joined.Keep(home, m) != nil {
		t.Fatal("could not join the home")
	}
	r, err := Start(Config{Home: home, Master: m, DBFile: filepath.Join(home, "db.sqlite"), Term: &fakeTerm{},
		Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": repo, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	r.keepCluster("Blue Harbor")
	return home, r, repo
}

func removedMark(t *testing.T, home string) joined.Removed {
	t.Helper()
	raw, ok := protected.New(home).Get("master", "removed")
	var m joined.Removed
	if !ok || json.Unmarshal([]byte(raw), &m) != nil {
		t.Fatalf("removed mark: %q", raw)
	}
	return m
}

func left(r *Runner) bool {
	select {
	case <-r.Left():
		return true
	default:
		return false
	}
}

// A home whose join set its own board aside, once removed, leaves: its mark names the cluster and the unpushed worktree, and Leave drops
// the credential, the relay place, the board copy and the runner's files while the mark and the record of the board set aside stay.
func TestARemovedHomeWithItsOwnBoardLeavesTheCluster(t *testing.T) {
	home, r, repo := removedHome(t, "db.set-aside-100.sqlite")
	if m, _ := joined.Of(home); m.Cluster != "Blue Harbor" {
		t.Fatalf("the cluster's name was not kept with the master: %+v", m)
	}
	for _, d := range []string{boardcopy.Dir(home), BuildDir(home)} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{DoorsFile(home), TokensFile(home), AppUpdateFile(home)} {
		if err := os.WriteFile(f, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := accountsrv.Save(home, accountsrv.Kept{Server: "https://accounts.test", Device: "dev_1", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	r.retire("master.test:7443", nil)
	if !left(r) {
		t.Fatal("the runner did not leave")
	}
	if m := removedMark(t, home); m.Cluster != "Blue Harbor" || m.Master != "master.test:7443" || len(m.Kept) != 1 || m.Kept[0] != repo {
		t.Fatalf("removed mark: %+v", m)
	}
	r.Close()
	if err := Leave(home, ""); err != nil {
		t.Fatal(err)
	}
	if joined.Holds(home) {
		t.Fatal("the master's credential stays")
	}
	if _, ok := accountsrv.Load(home); ok {
		t.Fatal("the place on the relay stays")
	}
	for _, p := range []string{boardcopy.Dir(home), BuildDir(home), DoorsFile(home), StateFile(home), TokensFile(home), AppUpdateFile(home)} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s stays", filepath.Base(p))
		}
	}
	if v, _ := joined.BoardOf(home); v != "db.set-aside-100.sqlite" || removedMark(t, home).Cluster != "Blue Harbor" {
		t.Fatal("the record of the board set aside or the mark went")
	}
	if _, err := os.Stat(repo); err != nil {
		t.Fatal("the unpushed worktree went")
	}
}

// A home with no board of its own (the app's home for a cluster beside the Mac's own) only stops when removed: it is marked, keeps
// its credential and never leaves, and no board was ever made there.
func TestARemovedHomeWithNoBoardOfItsOwnOnlyStops(t *testing.T) {
	home, r, repo := removedHome(t, "")
	r.retire("master.test:7443", nil)
	if left(r) {
		t.Fatal("a home with no board of its own left")
	}
	if m := removedMark(t, home); m.Cluster != "Blue Harbor" || len(m.Kept) != 1 || m.Kept[0] != repo {
		t.Fatalf("removed mark: %+v", m)
	}
	if !joined.Holds(home) {
		t.Fatal("the credential went")
	}
	if _, err := os.Stat(filepath.Join(home, "db.sqlite")); !os.IsNotExist(err) {
		t.Fatal("a runner made a board")
	}
}

// A home removed again at a later start, its sessions gone, keeps the worktrees its first mark named; one whose session did not stop
// stays in the cluster.
func TestASecondRetireKeepsTheFirstMarksWorktreesAndAnOpenSessionHoldsTheHome(t *testing.T) {
	home, r, repo := removedHome(t, "db.set-aside-100.sqlite")
	r.cfg.Term.(*fakeTerm).failClose = true
	r.retire("master.test:7443", nil)
	if left(r) {
		t.Fatal("left with a session still open")
	}
	r.cfg.Term.(*fakeTerm).failClose = false
	r.retire("master.test:7443", nil)
	r.retire("master.test:7443", nil)
	if m := removedMark(t, home); !left(r) || len(m.Kept) != 1 || m.Kept[0] != repo || m.Cluster != "Blue Harbor" {
		t.Fatalf("left %v, mark %+v", left(r), m)
	}
}

// Leave keeps the home's own sign-in as a master: only a place a cluster gave it goes.
func TestLeaveKeepsTheHomesOwnSignIn(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	if err := accountsrv.Save(home, accountsrv.Kept{Server: "https://accounts.test", Device: "dev_1", Key: "k", Own: true}); err != nil {
		t.Fatal(err)
	}
	if err := Leave(home, ""); err != nil {
		t.Fatal(err)
	}
	if _, ok := accountsrv.Load(home); !ok {
		t.Fatal("the home's own sign-in went")
	}
}

// A runner has no board: the account folders it logs in are the ones whose model lists it fetches.
func TestARunnerFetchesTheModelListsOfItsAccountFolders(t *testing.T) {
	bin, err := filepath.Abs("../../data/team/testdata/codexbin")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	home := t.TempDir()
	dir := filepath.Join(paths.AccountsDir(home), "cx")
	if err := os.MkdirAll(filepath.Join(dir, ".codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{"vendor": "codex", filepath.Join(".codex", "auth.json"): "{}"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	team.FetchModelLists(home, loggedIn(home), nil, t.Logf)
	if got := team.HeldModels(home, "cx"); !slices.Equal(got, []string{"gpt-6-luna"}) {
		t.Fatalf("held %q", got)
	}
}
