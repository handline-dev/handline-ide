package ghlogin

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/github"
)

// manager runs the stand-in gh with a scratch HOME, which the test writes authorized (and exit) into.
func manager(t *testing.T) (*Manager, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	bin, err := filepath.Abs("testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	m := &Manager{Home: home, GH: bin}
	t.Cleanup(m.Close)
	return m, home
}

func authorize(t *testing.T, exit string) {
	t.Helper()
	if exit != "" {
		if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "exit"), []byte(exit), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(os.Getenv("HOME"), "authorized"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

func waitState(t *testing.T, m *Manager, id, want string) Login {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if l, _ := m.ByID(id); l.State == want {
			return l
		}
	}
	l, _ := m.ByID(id)
	t.Fatalf("login is %+v, want %s", l, want)
	return l
}

// A login answers gh's device page and code, and once authorized the person is connected as the account gh api user names.
func TestLoginConnectsThePerson(t *testing.T) {
	m, home := manager(t)
	l, err := m.Start("p2")
	if err != nil || l.URL != "https://github.com/login/device" || l.Code != "ABCD-1234" || l.State != Waiting {
		t.Fatalf("start: %+v %v", l, err)
	}
	if _, err := m.Start("p2"); err == nil {
		t.Fatal("a second login of the same person while one waits was started")
	}
	if _, ok := github.Connected(home, "p2"); ok {
		t.Fatal("connected before authorizing")
	}
	authorize(t, "")
	if done := waitState(t, m, l.ID, Done); done.Account != "kim-gh" || done.Code != "" || done.URL != "" {
		t.Fatalf("done: %+v", done)
	}
	w, ok := github.Connected(home, "p2")
	if !ok || w.ID != 42 || w.Login != "kim-gh" || w.Name != "Kim" {
		t.Fatalf("connected %+v %v", w, ok)
	}
	if left, _ := filepath.Glob(filepath.Join(github.Root(home), ".p2-login-*")); len(left) != 0 {
		t.Fatalf("the login's folder was left: %v", left)
	}
}

// A login gh ends in failure connects no one and leaves a connection the person had as it was.
func TestAFailedLoginKeepsTheConnection(t *testing.T) {
	m, home := manager(t)
	pending, err := github.Pending(home, "p2")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pending, "hosts.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := github.Keep(home, "p2", pending, github.Who{ID: 7, Login: "before"}); err != nil {
		t.Fatal(err)
	}
	l, err := m.Start("p2")
	if err != nil {
		t.Fatal(err)
	}
	authorize(t, "1")
	if f := waitState(t, m, l.ID, Failed); f.Reason == "" {
		t.Fatalf("failed with no reason: %+v", f)
	}
	if w, ok := github.Connected(home, "p2"); !ok || w.Login != "before" {
		t.Fatalf("the connection before is %+v %v", w, ok)
	}
}

// A cancelled login connects no one, its gh is stopped, and a new login of the person may start.
func TestCancelStopsTheLogin(t *testing.T) {
	m, home := manager(t)
	l, err := m.Start("p2")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if got := m.Of("p2"); got == nil || got.State != Cancelled {
		t.Fatalf("after cancel: %+v", got)
	}
	if err := m.Cancel("ghlogin_nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("an unknown id: %v", err)
	}
	if _, ok := github.Connected(home, "p2"); ok {
		t.Fatal("a cancelled login connected")
	}
	again, err := m.Start("p2")
	if err != nil {
		t.Fatalf("a login after a cancelled one: %v", err)
	}
	m.CancelOf("p2") // its person removed
	authorize(t, "")
	m.Close()
	if l, _ := m.ByID(again.ID); l.State != Cancelled {
		t.Fatalf("the removed person's login: %+v", l)
	}
	if _, ok := github.Connected(home, "p2"); ok {
		t.Fatal("a removed person's login connected them")
	}
}
