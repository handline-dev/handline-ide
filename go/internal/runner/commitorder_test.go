package runner

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

type delayedBeatLink struct {
	calls   chan string
	answers chan []byte
	closed  chan struct{}
	once    sync.Once
}

func (link *delayedBeatLink) ReadMessage(time.Duration) ([]byte, error) {
	select {
	case answer := <-link.answers:
		return answer, nil
	case <-link.closed:
		return nil, os.ErrClosed
	}
}

func (link *delayedBeatLink) WriteMessage(data []byte) error {
	var call struct {
		ID     string `json:"id"`
		Method string `json:"method"`
	}
	if err := json.Unmarshal(data, &call); err != nil {
		return err
	}
	if call.Method == "node.heartbeat" {
		link.calls <- call.ID
	} else {
		link.answer(call.ID)
	}
	return nil
}

func (link *delayedBeatLink) Pending() bool { return false }
func (link *delayedBeatLink) Close() error  { link.once.Do(func() { close(link.closed) }); return nil }
func (link *delayedBeatLink) answer(id string) {
	data, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{}})
	link.answers <- data
}

func TestCommitHookWaitsForTheNextHeartbeatAnswer(t *testing.T) {
	runner, folder, _, _, _ := hookedWorktree(t)
	transport := &delayedBeatLink{calls: make(chan string, 8), answers: make(chan []byte, 8), closed: make(chan struct{})}
	link := rpc.NewLink(transport, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer link.Close()
	runner.mu.Lock()
	runner.link = link
	runner.mu.Unlock()
	defer func() { runner.mu.Lock(); runner.link = nil; runner.mu.Unlock() }()
	runner.beatSoon()
	var earlier string
	select {
	case earlier = <-transport.calls:
	case <-time.After(5 * time.Second):
		t.Fatal("the first heartbeat did not start")
	}
	before := runner.commitBeatVersion()
	done := make(chan error, 1)
	go func() {
		_, err := runner.local.Dispatch(runner.local.AgentCaller("bob"), "hl", folder, "work.committed", map[string]any{"folder": folder})
		done <- err
	}()
	deadline := time.NewTimer(time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer deadline.Stop()
	defer ticker.Stop()
	for runner.commitBeatVersion() == before {
		select {
		case <-deadline.C:
			t.Fatal("the hook did not save its commit")
		case <-ticker.C:
		}
	}
	transport.answer(earlier)
	var later string
	select {
	case later = <-transport.calls:
	case <-time.After(time.Second):
		t.Fatal("the post-commit heartbeat did not start")
	}
	select {
	case err := <-done:
		t.Fatalf("the old heartbeat released the hook: %v", err)
	default:
	}
	transport.answer(later)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("the later heartbeat did not release the hook")
	}
}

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

func TestCommitWaitsForAHeartbeatStartedAfterItWasSaved(t *testing.T) {
	link := &rpc.Link{}
	expected := session{Handle: "one", Folder: "/work"}
	runner := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) {}}, sessions: map[string]session{"a": expected}, link: link, beatNow: make(chan struct{}, 1), stop: make(chan struct{})}
	inFlight := runner.commitBeatVersion()
	commit := runner.noteCommitWith("a", expected, func(args ...string) (string, error) {
		if strings.Contains(strings.Join(args, " "), "HEAD^{commit}") {
			return "commit", nil
		}
		return "/repo/.git", nil
	})
	if commit == 0 {
		t.Fatal("the commit was not saved")
	}
	done := make(chan struct{})
	go func() { runner.waitCommitBeat("a", commit, time.Second); close(done) }()
	runner.commitBeatAnswered(link, inFlight, nil)
	runner.commitBeatAnswered(&rpc.Link{}, runner.commitBeatVersion(), nil)
	select {
	case <-done:
		t.Fatal("an earlier heartbeat or a replaced link released the commit")
	default:
	}
	runner.commitBeatAnswered(link, runner.commitBeatVersion(), nil)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("the later heartbeat did not release the commit")
	}
}

func TestCommitWaitIsBoundedAndDoesNotWaitWithoutALink(t *testing.T) {
	runner := &Runner{stop: make(chan struct{})}
	started := time.Now()
	runner.waitCommitBeat("a", 1, time.Second)
	if time.Since(started) > 200*time.Millisecond {
		t.Fatal("waited without a link")
	}
	runner.link = &rpc.Link{}
	started = time.Now()
	runner.waitCommitBeat("a", 1, 40*time.Millisecond)
	if elapsed := time.Since(started); elapsed < 30*time.Millisecond || elapsed > time.Second {
		t.Fatalf("slow heartbeat waited %s", elapsed)
	}
}

func TestCommitWaitRetriesOnlyItsOwnDroppedReport(t *testing.T) {
	link := &rpc.Link{}
	runner := &Runner{link: link, beatNow: make(chan struct{}, 1), stop: make(chan struct{}), commitBeat: 1}
	done := make(chan struct{})
	go func() { runner.waitCommitBeat("a", 1, time.Second); close(done) }()
	runner.commitBeatAnswered(link, 1, map[string]bool{"a": true})
	select {
	case <-done:
		t.Fatal("a dropped report released the hook")
	case <-runner.beatNow:
	case <-time.After(time.Second):
		t.Fatal("the dropped report was not retried")
	}
	runner.commitBeatAnswered(link, runner.commitBeatVersion(), map[string]bool{"other": true})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("another agent's dropped report held the hook")
	}
}

func TestCommitWaitStopsRetryingAtItsLimit(t *testing.T) {
	link := &rpc.Link{}
	runner := &Runner{link: link, beatNow: make(chan struct{}, 10), stop: make(chan struct{}), commitBeat: 1}
	done := make(chan struct{})
	go func() { runner.waitCommitBeat("a", 1, 550*time.Millisecond); close(done) }()
	runner.commitBeatAnswered(link, 1, map[string]bool{"a": true})
	count := 0
	for {
		select {
		case <-runner.beatNow:
			count++
			runner.commitBeatAnswered(link, runner.commitBeatVersion(), map[string]bool{"a": true})
		case <-done:
			if count < 1 || count > 3 {
				t.Fatalf("retried %d times", count)
			}
			return
		case <-time.After(2 * time.Second):
			t.Fatal("the hook exceeded its limit")
		}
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
	old := session{Handle: "%1", Session: "one", Pid: 4242, Folder: "/work", Launch: "old-launch"}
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
	if got.Pid != 4243 || got.Committed != "new" || got.Launch != "" {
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
	r.mu.Lock()
	first.Launch = "first-launch"
	r.sessions["bob"] = first
	r.mu.Unlock()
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
	if second.Handle != first.Handle || second.Session != "second" || second.Launch != "" {
		t.Fatalf("replacement: %+v", second)
	}
}
