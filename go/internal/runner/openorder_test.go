package runner

import (
	"testing"

	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/protocol/rpc"
)

type waitingTerminal struct {
	fakeTerm
	entered, proceed chan struct{}
	opens            int
}

func (f *waitingTerminal) CreateTerminal(command, cwd, title, agent string) (string, string) {
	f.opens++
	if f.opens == 1 {
		close(f.entered)
		<-f.proceed
	}
	return f.fakeTerm.CreateTerminal(command, cwd, title, agent)
}

func TestOpensAreOrderedAcrossReplacedLinks(t *testing.T) {
	home := t.TempDir()
	term := &waitingTerminal{entered: make(chan struct{}), proceed: make(chan struct{})}
	r := &Runner{cfg: Config{Home: home, Term: term, Tokens: &fakeTokens{kept: map[string]int{}}, Log: func(string, ...any) {}},
		sessions: map[string]session{}, ended: map[string]session{}, sent: map[string]map[string]homefiles.Stamp{},
		stop: make(chan struct{}), beatNow: make(chan struct{}, 1)}
	old, next := rpc.NewLink(nil, nil), rpc.NewLink(nil, nil)
	r.mu.Lock()
	r.link = old
	r.mu.Unlock()
	first := make(chan error, 1)
	go func() { _, err := r.open(old, "bob", "first", home, "claude"); first <- err }()
	<-term.entered
	r.mu.Lock()
	r.link = next
	r.mu.Unlock()
	second := make(chan error, 1)
	go func() { _, err := r.open(next, "bob", "second", home, "claude"); second <- err }()
	close(term.proceed)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	r.mu.Lock()
	current := r.sessions["bob"]
	r.link = nil
	r.mu.Unlock()
	if current.Session != "second" || len(term.closed) != 1 {
		t.Fatalf("session %+v, closed %v", current, term.closed)
	}
	if _, err := r.open(old, "bob", "stale", home, "claude"); err == nil {
		t.Fatal("a replaced link opened a terminal")
	}
}

func TestOpenRefusesWhenPreviousTerminalCannotClose(t *testing.T) {
	home := t.TempDir()
	term := &fakeTerm{failClose: true}
	old := session{Handle: "%1", Session: "old", Pid: 7, Folder: home}
	r := &Runner{cfg: Config{Home: home, Term: term, Tokens: &fakeTokens{kept: map[string]int{}}, Log: func(string, ...any) {}}, sessions: map[string]session{"bob": old}}
	if _, err := r.open(nil, "bob", "new", home, "claude"); err == nil {
		t.Fatal("opened after the old terminal refused to close")
	}
	if got := r.sessions["bob"]; !got.same(old) {
		t.Fatalf("old session replaced: %+v", got)
	}
}
