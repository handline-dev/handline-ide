package compose

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/lifecycle"
)

// fakeTerminals is a terminal host with no tmux: it opens panes, records what is typed and ended, and shows a screen per pane.
type fakeTerminals struct {
	mu      sync.Mutex
	live    map[string]bool
	opened  []string // "cwd|title|command"
	sent    []string
	closed  []string
	screen  []string
	panePid map[string]int // the process each pane runs; none reads as unknown
	// started runs when a terminal is opened, as the launch line would start a session in it.
	started func(cwd string)
	// running, when set, makes the host list its panes: each live one runs it in front of its shell.
	running string
}

func newFakeTerminals() *fakeTerminals {
	return &fakeTerminals{live: map[string]bool{}, screen: []string{"~/work $ "}}
}

func (f *fakeTerminals) Name() string                                   { return "fake" }
func (f *fakeTerminals) Available() bool                                { return true }
func (f *fakeTerminals) WaitIdle(string, int, func([]string) bool) bool { return true }
func (f *fakeTerminals) ListTerminals() map[string]bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]bool{}
	for h := range f.live {
		out[h] = true
	}
	return out
}

func (f *fakeTerminals) PanePid(handle string) int { return f.panePid[handle] }

// ListPanes is the panes, or (nil, false) when the host is not set to list them.
func (f *fakeTerminals) ListPanes() ([]term.Pane, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running == "" {
		return nil, false
	}
	var panes []term.Pane
	for h := range f.live {
		panes = append(panes, term.Pane{Handle: h, Command: f.running})
	}
	return panes, true
}
func (f *fakeTerminals) ReadScreen(string, int) *term.Screen {
	return &term.Screen{Tail: f.screen, Source: "screen"}
}
func (f *fakeTerminals) Send(_, text string, enter bool) (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, text)
	return true, ""
}
func (f *fakeTerminals) CreateTerminal(command, cwd, title, agent string) (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	handle := "%" + string(rune('1'+len(f.opened)))
	f.live[handle] = true
	f.opened = append(f.opened, cwd+"|"+title+"|"+command)
	if f.started != nil {
		f.started(cwd)
	}
	// `hl launch --prompt-file F` reads the file and deletes it: the daemon knows its session took the prompt by the file being gone.
	if _, file, ok := strings.Cut(command, "--prompt-file "); ok {
		os.Remove(strings.Fields(file)[0])
	}
	return handle, ""
}
func (f *fakeTerminals) CloseTerminal(handle string, _ bool) (bool, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.live, handle)
	f.closed = append(f.closed, handle)
	return true, ""
}
func (f *fakeTerminals) RespawnTerminal(string) (bool, string) { return true, "" }

func (f *fakeTerminals) term() *term.Term {
	t := term.New(f, claudecode.ScreenFor)
	vc := &virtualClock{}
	t.Now, t.Sleep = vc.now, vc.sleep
	return t
}

func gitRepo(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	return repo
}

// sessionRecordIn is a started hook that writes the record `hl launch` would leave under config dir for a running session in cwd.
func sessionRecordIn(dir string) func(cwd string) {
	return func(cwd string) {
		os.MkdirAll(filepath.Join(dir, "sessions"), 0o755)
		os.WriteFile(filepath.Join(dir, "sessions", strconv.Itoa(os.Getpid())+".json"), []byte(`{"cwd":"`+cwd+`","sessionId":"s"}`), 0o644)
	}
}

func wakeSessionRecordIn(t *testing.T, q dbpkg.Q, agent, dir string) func(string) {
	t.Helper()
	return func(cwd string) {
		sessionRecordIn(dir)(cwd)
		wake, err := dbpkg.WakeLaunchOf(q, agent)
		if err != nil || wake == nil {
			t.Fatalf("wake: %+v %v", wake, err)
		}
		row, err := dbpkg.GetAgentState(q, agent)
		if err != nil {
			t.Fatal(err)
		}
		resume := ""
		if row != nil {
			resume = row.ResumeSession.String
		}
		if _, err := dbpkg.AddEvent(q, agent, dbpkg.SessionPreparedKind, dbpkg.KV{K: "wake", V: wake.ID}, dbpkg.KV{K: "launch", V: "launch"}, dbpkg.KV{K: "resumes", V: resume}, dbpkg.KV{K: "account", V: "a1"}); err != nil {
			t.Fatal(err)
		}
	}
}

// A terminal agent's spawn takes a desk from the pool (desk-<n> beside the repo, never a folder named after the agent) and opens its
// tmux window there, keeping the handle on the row.
func TestATerminalAgentIsStartedInADeskFromThePoolAndItsHandleKept(t *testing.T) {
	ft := newFakeTerminals()
	p, lc, _, _ := wiredWith(t, ft)
	d := p.db
	bob := teamtest.Key(t, p.home, "bob")
	repo, _ := filepath.EvalSymlinks(gitRepo(t))
	// the session `hl launch` would start: its record under the account's config directory, for a process that is running
	dir, _ := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
	if err := dbpkg.SetAccount(d, bob, "a1", "recorded"); err != nil {
		t.Fatal(err)
	}
	ft.started = sessionRecordIn(dir)
	teamtest.Set(t, p.home, "bob", "repo", repo)
	ok, said, err := lc.Spawns.SpawnWith(bob, repo, lifecycle.SpawnOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if !ok || strings.Contains(said, "WARNING") {
		t.Fatalf("a session runs in it: %v %q", ok, said)
	}
	if len(ft.opened) != 1 || !strings.HasSuffix(ft.opened[0], "|"+bob+"|"+lifecycle.CommandFor("", "", "", bob)) ||
		!regexp.MustCompile(`^`+regexp.QuoteMeta(repo)+`\.worktrees\.noindex/lead-[0-9a-f]{6}\|`).MatchString(ft.opened[0]) {
		t.Fatalf("%v %q opened %q", ok, said, ft.opened)
	}
	if h, _ := dbpkg.Terminal(d, bob); h != "%1" {
		t.Fatalf("the handle of the terminal is kept: %q", h)
	}
	if _, err := os.Stat(strings.SplitN(ft.opened[0], "|", 2)[0]); err != nil {
		t.Fatal("the desk was made beside the repo")
	}
}

func TestAWakesLaunchIsShownStartingAtOnceAndUntilItsSessionsFirstHook(t *testing.T) {
	ft := newFakeTerminals()
	ft.running = "claude"
	p, _, env, _ := wiredWith(t, ft)
	bob := teamtest.Key(t, p.home, "bob")
	d := p.db
	tracker := &turns.Tracker{Agent: func(h string) string { a, _ := dbpkg.AgentOfTerminal(d, h); return a }}
	cfg := cfgOf(p)
	cfg.Turns = tracker
	lc := p.Lifecycle(cfg, LifecycleConfig{Env: env})
	p.Tick(cfg, TickConfig{Terminals: true}) // wires the tracker's changes to the view; it never ticks here
	wt, _ := filepath.EvalSymlinks(t.TempDir())
	dir, _ := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
	dbpkg.SetAccount(d, bob, "a1", "recorded")
	ft.started = wakeSessionRecordIn(t, d, bob, dir)
	_ = sessionstate.Terminal(d, bob, "", wt)
	sessiontest.Close(d, bob, "11111111-1111-4111-8111-111111111111")
	dbpkg.AddRequest(d, dbpkg.NewRequest{Requester: "p1", Target: bob, Body: "begin", Kind: "ask"})
	state := func() string {
		t.Helper()
		var raw string
		if err := d.QueryRow("SELECT view FROM agent_view WHERE agent = ?", bob).Scan(&raw); err != nil {
			t.Fatalf("no row: %v", err)
		}
		var v map[string]any
		json.Unmarshal([]byte(raw), &v)
		s, _ := v["state"].(string)
		return s
	}
	if ok, said, err := lc.Manager.WakeAgent(bob, lifecycle.WakeOpts{Warm: true}); err != nil || !ok {
		t.Fatalf("%v %q %v", ok, said, err)
	}
	// hl launch has kept no start of its own here, and nothing ticked: the daemon's own launch said so
	if s := state(); s != "starting" {
		t.Fatalf("after the launch: %s, want starting", s)
	}
	dbpkg.AddEvent(d, bob, "SessionStart") // what the hook recorder writes, then tells the tracker
	tracker.Hook(bob, "SessionStart", map[string]any{}, time.Now().Unix())
	if s := state(); s == "starting" {
		t.Fatal("the session's first hook ends starting")
	}
}

func TestAClosedTerminalAgentIsWokenInANewTerminalResumingItsSession(t *testing.T) {
	ft := newFakeTerminals()
	p, lc, _, _ := wiredWith(t, ft)
	bob := teamtest.Key(t, p.home, "bob")
	d := p.db
	wt, _ := filepath.EvalSymlinks(gitRepo(t)) // the agent's own folder: its workspace's repository
	teamtest.Set(t, p.home, "bob", "repo", wt)
	dir, _ := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
	if err := dbpkg.SetAccount(d, bob, "a1", "recorded"); err != nil {
		t.Fatal(err)
	}
	ft.started = wakeSessionRecordIn(t, d, bob, dir)
	_ = sessionstate.Terminal(d, bob, "", wt) // its pane was closed with its session
	if err := sessiontest.Close(d, bob, "11111111-1111-4111-8111-111111111111"); err != nil {
		t.Fatal(err)
	}
	if _, err := dbpkg.AddRequest(d, dbpkg.NewRequest{Requester: "p1", Target: bob, Body: "begin", Kind: "ask"}); err != nil {
		t.Fatal(err)
	}
	ok, said, err := lc.Manager.WakeAgent(bob, lifecycle.WakeOpts{Warm: true})
	if err != nil || !ok {
		t.Fatalf("%v %q %v (opened %q)", ok, said, err, ft.opened)
	}
	if len(ft.opened) != 1 || !strings.HasPrefix(ft.opened[0], wt+"|"+bob+"|") || !strings.Contains(ft.opened[0], "--resume 11111111-1111-4111-8111-111111111111") {
		t.Fatalf("opened %q", ft.opened)
	}
	if h, _ := dbpkg.Terminal(d, bob); h != "%1" {
		t.Fatalf("the new terminal's handle: %q", h)
	}
}
