package compose

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states/statestest"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type foreignPane struct{ *fakeTerminals }

func (foreignPane) PaneAgent(string) (string, bool) { return "another-agent", true }

func TestPaneCLIDoesNotTakeAPaneStampedForAnotherAgent(t *testing.T) {
	p, home := rig(t)
	ft := newFakeTerminals()
	ft.panePid = map[string]int{"%1": os.Getpid()}
	p.LC = &Lifecycle{term: term.New(foreignPane{ft}, claudecode.ScreenFor)}
	if pid, known := p.paneCLI(teamtest.Key(t, home, "alice"), "%1"); pid != 0 || known {
		t.Fatalf("pid=%d known=%v", pid, known)
	}
}

func TestPaneProcessFindsOnlyAnUnambiguousVendorCLI(t *testing.T) {
	commands := map[string]bool{"codex": true}
	for _, test := range []struct {
		name    string
		parents map[int]int
		exes    map[int]string
		pid     int
		known   bool
	}{
		{"nearest", map[int]int{10: 1, 11: 10, 12: 11}, map[int]string{10: "sh", 11: "/bin/codex", 12: "/bin/codex"}, 11, true},
		{"pane is cli", map[int]int{10: 1}, map[int]string{10: "/bin/codex"}, 10, true},
		{"none", map[int]int{10: 1, 11: 10, 12: 1}, map[int]string{10: "sh", 11: "sleep", 12: "codex"}, 0, true},
		{"two candidates", map[int]int{10: 1, 11: 10, 12: 10}, map[int]string{10: "sh", 11: "codex", 12: "codex"}, 0, false},
		{"unreadable", map[int]int{10: 1, 11: 10}, map[int]string{10: "sh"}, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			pid, known := paneProcess(test.parents, 10, commands, func(pid int) string { return test.exes[pid] }, func(int) bool { return true })
			if pid != test.pid || known != test.known {
				t.Fatalf("pid=%d known=%v", pid, known)
			}
		})
	}
}

type paneRestartTerminal struct {
	lifecycle.Terminal
	child  *exec.Cmd
	closed bool
}

func (p *paneRestartTerminal) Available() bool                      { return true }
func (p *paneRestartTerminal) WaitIdle(string) bool                 { return true }
func (p *paneRestartTerminal) WaitDrawn(string) bool                { return true }
func (p *paneRestartTerminal) DialogUp(string) *term.Blocker        { return nil }
func (p *paneRestartTerminal) BackgroundWork(string) (string, bool) { return "", true }
func (p *paneRestartTerminal) CloseTerminal(string) (bool, string) {
	if err := p.child.Process.Kill(); err != nil {
		return false, err.Error()
	}
	_ = p.child.Wait()
	p.closed = true
	return true, ""
}

type paneRestartTyping struct{}

func (paneRestartTyping) TakeTerminal(string) (func(), bool) { return func() {}, true }

type paneRestartObserver struct{}

func (paneRestartObserver) LiveSessions() (map[string]int, bool) { return map[string]int{}, true }

type paneRestartAgents struct{ lifecycle.AgentsPort }

func (paneRestartAgents) ReadConfig(string) error { return nil }

type paneRestartHandoff struct{ lifecycle.HandoffPort }

func (paneRestartHandoff) ContextFull(db.Q, string, string) bool { return false }
func (paneRestartHandoff) ClearNote(db.Q, string)                {}

type paneRestartLaunch struct{ lifecycle.Launch }

func (paneRestartLaunch) WorkspaceWait(db.Q, string) *lifecycle.WakeWait            { return nil }
func (paneRestartLaunch) WakeWait(db.Q, string, *db.AgentState) *lifecycle.WakeWait { return nil }
func (paneRestartLaunch) AccountFor(db.Q, string, bool) string                      { return "account" }
func (paneRestartLaunch) SignedOut(string, string) string                           { return "" }
func (paneRestartLaunch) Placing() func()                                           { return func() {} }
func (paneRestartLaunch) CommandFor(string, string, string, string) (string, error) {
	return "launch", nil
}

type paneRestartDelivery struct {
	lifecycle.Delivery
	q db.Q
}

func (paneRestartDelivery) SessionStillDrawn(string) bool { return false }
func (d paneRestartDelivery) SelectWake(db.Q, string) (*supervisor.WakeSelection, error) {
	return nil, nil
}
func (d paneRestartDelivery) RecordWakeTold(db.Q, string, int64, string) error { return nil }
func (d paneRestartDelivery) WakeTyped(int64)                                  {}
func (d paneRestartDelivery) WaitForSession(agent string, _ int, prompt string) bool {
	sessiontest.TakeWake(d.q, agent, prompt, "prepared", "session", "account")
	return true
}

type paneRestartSpawn struct {
	lifecycle.Spawner
	commands []string
}

func (s *paneRestartSpawn) WorktreePath(path string) string { return path }
func (s *paneRestartSpawn) StartIn(_, _, command string) (bool, string, error) {
	s.commands = append(s.commands, command)
	return true, "", nil
}

func TestRestartEndsAnUnlistedPaneSessionAndResumesIt(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	if err := os.WriteFile(source, []byte("package main\nimport \"time\"\nfunc main(){time.Sleep(time.Minute)}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "codex")
	if out, err := exec.Command("go", "build", "-o", binary, source).CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	child := exec.Command(binary)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	p, home := rig(t)
	ft := newFakeTerminals()
	ft.live["%1"] = true
	ft.panePid = map[string]int{"%1": os.Getpid()}
	p.LC = &Lifecycle{term: ft.term()}
	p.turns = &turns.Tracker{}
	agent := teamtest.Key(t, home, "alice")
	p.turns.Hook(agent, "UserPromptSubmit", map[string]any{}, 1)
	p.turns.Hook(agent, "StopFailure", map[string]any{"error": "authentication_failed"}, 2)
	if err := sessionstate.Terminal(p.db, agent, "%1", dir); err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(p.db, agent, "stuck", "stopped", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(p.db, agent, "SessionStart", db.KV{K: "session_id", V: "session"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHandoff(p.db, agent, "kept"); err != nil {
		t.Fatal(err)
	}
	expected, err := db.GetAgentState(p.db, agent)
	if err != nil {
		t.Fatal(err)
	}
	terminal := &paneRestartTerminal{child: child}
	spawn := &paneRestartSpawn{}
	manager := &lifecycle.Manager{Q: p.db, Home: home, Log: func(string, ...any) {}, Term: terminal, TermRun: termRun{p}, Typing: paneRestartTyping{},
		Observe: paneRestartObserver{}, Agents: paneRestartAgents{}, Handoff: paneRestartHandoff{}, Launch: paneRestartLaunch{}, Delivery: paneRestartDelivery{q: p.db}, Spawn: spawn}
	ok, said, err := manager.RestartAgent(agent, lifecycle.SessionStatus{SessionID: "session"}, lifecycle.RestartOpts{By: "person", Person: true, ExpectedStop: expected})
	if err != nil || !ok || !terminal.closed || len(spawn.commands) != 1 || !strings.Contains(spawn.commands[0], "--resume session") {
		t.Fatalf("ok=%v said=%q err=%v closed=%v commands=%v", ok, said, err, terminal.closed, spawn.commands)
	}
}

func TestASessionWithoutAListedRecordIsFoundInItsPane(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "main.go")
	if err := os.WriteFile(source, []byte("package main\nimport \"time\"\nfunc main(){time.Sleep(time.Minute)}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "codex")
	if out, err := exec.Command("go", "build", "-o", binary, source).CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	child := exec.Command(binary)
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	p, home := rig(t)
	terminal := newFakeTerminals()
	terminal.live["%1"] = true
	terminal.panePid = map[string]int{"%1": os.Getpid()}
	p.LC = &Lifecycle{term: terminal.term()}
	agent := teamtest.Key(t, home, "alice")
	if err := sessionstate.Terminal(p.db, agent, "%1", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(p.db, agent, "SessionStart", db.KV{K: "session_id", V: "session"}); err != nil {
		t.Fatal(err)
	}
	rec, _, found := p.terminalSession(agent, map[string]bool{"%1": true})
	if found != sessionFound || rec.Pid != child.Process.Pid || rec.SessionID != "" || rec.Status != "unknown" {
		t.Fatalf("record=%+v found=%v", rec, found)
	}
	if rec, _, found = p.terminalSession(agent, map[string]bool{}); found != sessionFound || rec.Pid != child.Process.Pid {
		t.Fatalf("pane exists despite a stale terminal list: record=%+v found=%v", rec, found)
	}
}
