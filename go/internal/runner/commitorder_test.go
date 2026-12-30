package runner

import (
	"errors"
	"strings"
	"testing"
)

type waitingRespawn struct {
	fakeTerm
	entered, proceed chan struct{}
}

func (term *waitingRespawn) RespawnTerminal(string) (bool, string) {
	close(term.entered)
	<-term.proceed
	term.respawns++
	return true, ""
}

func blockedCommitRead(entered, proceed chan struct{}) func(...string) (string, error) {
	return func(args ...string) (string, error) {
		if len(args) == 0 {
			return "", errors.New("missing arguments")
		}
		if strings.Contains(strings.Join(args, " "), "HEAD^{commit}") {
			close(entered)
			<-proceed
			return "old-sha", nil
		}
		return "/repo/.git", nil
	}
}

func TestCommitReadCannotOverwriteAReplacementSession(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": {Handle: "old", Folder: "/work"}}}
	entered, proceed := make(chan struct{}), make(chan struct{})
	git := blockedCommitRead(entered, proceed)
	done := make(chan struct{})
	go func() { r.noteCommitWith("a", session{Handle: "old", Folder: "/work"}, git); close(done) }()
	<-entered
	r.mu.Lock()
	r.sessions["a"] = session{Handle: "new", Folder: "/work", Committed: "new-sha"}
	r.mu.Unlock()
	close(proceed)
	<-done
	if got := r.sessions["a"].Committed; got != "new-sha" {
		t.Fatalf("new session has %q", got)
	}
}

func TestCommitReadRejectsReusedHandle(t *testing.T) {
	for _, ids := range []bool{false, true} {
		t.Run(map[bool]string{false: "older runner", true: "session ids"}[ids], func(t *testing.T) {
			old := session{Handle: "%0", Pid: 1, Folder: "/work"}
			next := session{Handle: "%0", Pid: 2, Folder: "/work", Committed: "new"}
			if ids {
				old.Session, next.Session = "one", "two"
			}
			r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": old}}
			entered, proceed, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			go func() { r.noteCommitWith("a", old, blockedCommitRead(entered, proceed)); close(done) }()
			<-entered
			r.mu.Lock()
			r.sessions["a"] = next
			r.mu.Unlock()
			close(proceed)
			<-done
			if got := r.sessions["a"].Committed; got != "new" {
				t.Fatalf("replacement commit = %q", got)
			}
		})
	}
}

func TestHeldRescueMatchesSessionAndCommit(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}}
	r.keepRescued(rescuedWork{Agent: "a", Session: "one", Repo: "/repo", Branch: "first", SHA: "same"})
	r.keepRescued(rescuedWork{Agent: "b", Session: "two", Repo: "/repo", Branch: "second", SHA: "same"})
	r.keepRescuesHeld([]any{"same", map[string]any{"session": "one", "sha": "same"}})
	if got := r.rescuedNow(); len(got) != 1 || got[0].Session != "two" {
		t.Fatalf("rescues: %+v", got)
	}
	if _, ok := r.rescueOf("b", "same"); !ok {
		t.Fatal("the other rescue cannot be pulled")
	}
}

func TestAStopForAnOlderBeatDoesNotRescueItsReplacement(t *testing.T) {
	old := session{Handle: "%0", Session: "one", Pid: 1}
	next := session{Handle: "%0", Session: "two", Pid: 2}
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": next}}
	r.rescue("a", old)
	if got := r.sessions["a"]; !got.same(next) {
		t.Fatalf("replacement was stopped: %+v", got)
	}
}

func TestLaterCommitReadWinsWhenEarlierFinishesLast(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": {Handle: "one", Folder: "/work"}}}
	entered, proceed := make(chan struct{}), make(chan struct{})
	old := blockedCommitRead(entered, proceed)
	newer := func(args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "HEAD^{commit}") {
			return "new-sha", nil
		}
		return "/repo/.git", nil
	}
	done := make(chan struct{})
	go func() { r.noteCommitWith("a", session{Handle: "one", Folder: "/work"}, old); close(done) }()
	<-entered
	r.noteCommitWith("a", session{Handle: "one", Folder: "/work"}, newer)
	close(proceed)
	<-done
	if got := r.sessions["a"].Committed; got != "new-sha" {
		t.Fatalf("session has %q", got)
	}
}

func TestFailedLaterCommitReadDoesNotSuppressEarlierSuccess(t *testing.T) {
	s := session{Handle: "one", Folder: "/work"}
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": s}}
	entered, proceed, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() { r.noteCommitWith("a", s, blockedCommitRead(entered, proceed)); close(done) }()
	<-entered
	r.noteCommitWith("a", s, func(...string) (string, error) { return "", errors.New("read failed") })
	close(proceed)
	<-done
	if got := r.sessions["a"].Committed; got != "old-sha" {
		t.Fatalf("successful read was lost: %q", got)
	}
}

func TestForgetSessionIgnoresACommitNotedSinceTheRead(t *testing.T) {
	old := session{Handle: "%1", Session: "one", Pid: 1}
	current := old
	current.Committed, current.Repo, current.commitRead = "new", "/repo", 1
	r := &Runner{cfg: Config{Home: t.TempDir(), Tokens: &fakeTokens{kept: map[string]int{}}}, sessions: map[string]session{"a": current}, ended: map[string]session{}}
	if err := r.forgetSession("a", old); err != nil {
		t.Fatal(err)
	}
	if _, ok := r.sessions["a"]; ok {
		t.Fatal("a commit update kept a closed session")
	}
}

func TestRespawnKeepsACommitNotedWhileItWaited(t *testing.T) {
	term := &waitingRespawn{entered: make(chan struct{}), proceed: make(chan struct{})}
	old := session{Handle: "%1", Session: "one", Pid: 4242, Folder: "/work"}
	r := &Runner{cfg: Config{Home: t.TempDir(), Term: term, Tokens: &fakeTokens{kept: map[string]int{}}, Log: func(string, ...any) {}}, sessions: map[string]session{"a": old}, ended: map[string]session{}}
	done := make(chan error, 1)
	go func() { _, err := r.respawn("%1"); done <- err }()
	<-term.entered
	r.noteCommitWith("a", old, func(args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "HEAD^{commit}") {
			return "new", nil
		}
		return "/repo/.git", nil
	})
	close(term.proceed)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	got := r.sessions["a"]
	if got.Pid != 4243 || got.Committed != "new" {
		t.Fatalf("respawn: %+v", got)
	}
}

func TestSessionIdentitySurvivesRespawnAndRescue(t *testing.T) {
	home := t.TempDir()
	tm, tokens := &fakeTerm{}, &fakeTokens{kept: map[string]int{}}
	r, err := Start(Config{Home: home, Term: tm, Tokens: tokens, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	_, err = r.serve("runner.terminal.open", map[string]any{"agent": "bob", "session": "first", "folder": home, "command": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.serve("runner.respawn", map[string]any{"handle": "%1"})
	if err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	first := r.sessions["bob"]
	r.mu.Unlock()
	if first.Session != "first" {
		t.Fatalf("respawn session: %+v", first)
	}
	r.keepRescued(rescuedWork{Agent: "bob", Session: first.Session, Repo: "/repo", Branch: "rescue", SHA: "sha"})
	_, err = r.serve("runner.terminal.open", map[string]any{"agent": "bob", "session": "second", "folder": home, "command": "claude"})
	if err != nil {
		t.Fatal(err)
	}
	rescues := r.rescuedNow()
	if len(rescues) != 1 || rescues[0].Session != "first" {
		t.Fatalf("rescues: %+v", rescues)
	}
	r.mu.Lock()
	second := r.sessions["bob"]
	r.mu.Unlock()
	if second.Handle != first.Handle || second.Session != "second" {
		t.Fatalf("replacement: %+v", second)
	}
}
