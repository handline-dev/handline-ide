package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeepMainSessionsReplacesOldRunnerState(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(StateFile(home), []byte(`{"old":{"handle":"%9"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	err := KeepMainSessions(home, []MainSession{{Agent: "worker", Handle: "%1", Pid: 7, Folder: "/work", AgentDir: "agents/worker", Memory: "agents/worker/memory"}})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(StateFile(home))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]session
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["worker"].Handle != "%1" || got["worker"].Pid != 7 || got["worker"].Agent != "agents/worker" || got["worker"].Memory != "agents/worker/memory" || got["worker"].Session != "" {
		t.Fatalf("sessions: %+v", got)
	}
}

func TestKeptMainSessionCanReportItsExistingCommit(t *testing.T) {
	isolate(t)
	_, folder := origin(t)
	sha := gitT(t, "-C", folder, "rev-parse", "HEAD")
	home := t.TempDir()
	if err := KeepMainSessions(home, []MainSession{{Agent: "worker", Handle: "%1", Pid: 7, Folder: folder}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(StateFile(home))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]session
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home, Log: func(string, ...any) {}}, sessions: got, stop: make(chan struct{}), beatNow: make(chan struct{}, 1)}
	r.noteCommit("worker", got["worker"])
	if got["worker"].Committed != sha || !sameFolder(got["worker"].Repo, folder) {
		t.Fatalf("work: %+v", got["worker"])
	}
}

type changingTerm struct {
	*fakeTerm
	live map[string]bool
	pid  int
}

func (term *changingTerm) ListTerminals() map[string]bool { return term.live }
func (term *changingTerm) PanePid(string) int             { return term.pid }

func TestUnknownTerminalListKeepsSessionUntilTheHostAnswers(t *testing.T) {
	isolate(t)
	_, folder := origin(t)
	if err := os.WriteFile(filepath.Join(folder, "uncommitted"), []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	terminal := &changingTerm{fakeTerm: &fakeTerm{}}
	kept := session{Handle: "%1", Folder: folder}
	r := &Runner{cfg: Config{Home: t.TempDir(), Term: terminal, Tokens: &fakeTokens{kept: map[string]int{}}, Log: func(string, ...any) {}},
		sessions: map[string]session{"worker": kept}, ended: map[string]session{}, rescuing: map[string]bool{}, rescueFails: map[string]int{}, stop: make(chan struct{})}
	r.endGone()
	if left := r.rescueNow("worker"); left != folder {
		t.Fatalf("unknown terminal list left %q, want %q", left, folder)
	}
	if !r.holds("worker") || r.sessionPid("worker") != 0 {
		t.Fatal("unknown list or pid lost the session")
	}
	if r.sessions["worker"].Rescued {
		t.Fatal("work was rescued while the session could still change it")
	}
	if branches := gitT(t, "-C", folder, "branch", "--list", "rescue/worker-*"); branches != "" {
		t.Fatal("unknown terminal list created a rescue branch")
	}
	terminal.pid = 42
	if r.sessionPid("worker") != 42 || r.sessions["worker"].Pid != 0 {
		t.Fatal("the pid was not read without changing the identity")
	}
	if err := os.WriteFile(filepath.Join(folder, "uncommitted"), []byte("later"), 0600); err != nil {
		t.Fatal(err)
	}
	terminal.live = map[string]bool{"%1": true}
	r.rescue("worker", kept)
	if r.holds("worker") || len(terminal.closed) != 1 {
		t.Fatal("the stop was not retried")
	}
	branch := strings.TrimSpace(gitT(t, "-C", folder, "branch", "--format=%(refname:short)", "--list", "rescue/worker-*"))
	if branch == "" || gitT(t, "-C", folder, "show", branch+":uncommitted") != "later" {
		t.Fatal("the rescue did not keep the later edit")
	}
}

func TestGoneKeptSessionIsForgottenWhenTheHostListsTerminals(t *testing.T) {
	isolate(t)
	_, folder := origin(t)
	if err := os.WriteFile(filepath.Join(folder, "uncommitted"), []byte("work"), 0600); err != nil {
		t.Fatal(err)
	}
	terminal := &changingTerm{fakeTerm: &fakeTerm{}, live: map[string]bool{}}
	r := &Runner{cfg: Config{Home: t.TempDir(), Term: terminal, Tokens: &fakeTokens{kept: map[string]int{}}, Log: func(string, ...any) {}},
		sessions: map[string]session{"worker": {Handle: "%1", Folder: folder}}, ended: map[string]session{}, rescuing: map[string]bool{}, rescueFails: map[string]int{}, stop: make(chan struct{})}
	r.endGone()
	r.wg.Wait()
	if r.holds("worker") {
		t.Fatal("the gone session was kept")
	}
	if branches := gitT(t, "-C", folder, "branch", "--list", "rescue/worker-*"); branches == "" {
		t.Fatal("the gone session's work was not rescued")
	}
}
