package daemon

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

// loginStates are the login states the accounts topic said for the account, in order.
func loginStates(t *testing.T, h *stream.Hub) (states []string) {
	t.Helper()
	rows, err := h.Log.Since(0, []string{"accounts"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rows {
		var a struct {
			Name  string
			Login struct{ State string }
		}
		if e.Type != "account.changed" || json.Unmarshal(e.Data, &a) != nil || a.Name != "main" {
			t.Fatalf("%s %s", e.Type, e.Data)
		}
		if strings.Contains(string(e.Data), "claude.example") || strings.Contains(string(e.Data), `"url"`) {
			t.Fatalf("the authorize URL is in the stream_log: %s", e.Data)
		}
		states = append(states, a.Login.State)
	}
	return
}

func loginDaemon(t *testing.T, script string) *Daemon {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	d := &Daemon{db: db, cfg: Config{Home: home, Log: func(string, ...any) {}}, hub: stream.NewHub()}
	d.logins = newLogins(d.cfg)
	d.logins.Lookup = func(string) (string, error) { return bin, nil }
	d.hub.Log = &stream.Log{DB: db}
	d.logins.Changed = d.loginMoved
	t.Cleanup(d.logins.Close)
	return d
}

func awaitStates(t *testing.T, d *Daemon, n int) []string {
	t.Helper()
	for i := 0; i < 400; i++ {
		if states := loginStates(t, d.hub); len(states) >= n {
			return states
		}
		time.Sleep(10 * time.Millisecond)
	}
	states := loginStates(t, d.hub)
	t.Fatalf("the accounts topic said %v, wanted %d states", states, n)
	return nil
}

func TestALoginSaysWaitingThenDoneOnTheAccountsTopic(t *testing.T) {
	// The login holds until the test has seen waiting: a login that finishes first would make the waiting event read the state it has
	// by then, and the topic would say done twice.
	release := filepath.Join(t.TempDir(), "release")
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\nwhile [ ! -e '"+release+"' ]; do sleep 0.02; done\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n")
	t.Setenv("SANDBOX_RUNTIME", "")
	t.Cleanup(func() { os.WriteFile(release, nil, 0o644) }) // a failure before the release must not leave the fake login spinning
	if _, err := d.logins.Start("main"); err != nil {
		t.Fatal(err)
	}
	if got := awaitStates(t, d, 1); got[0] != "waiting" {
		t.Fatalf("%v", got)
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	got := awaitStates(t, d, 2)
	if got[0] != "waiting" || got[1] != "done" {
		t.Fatalf("%v", got)
	}
}

// What an account.changed says is the state of the move that announced it, not the state the login has when the announcement is made.
func TestAnAnnouncementSaysTheStateOfItsMoveNotTheLoginsStateNow(t *testing.T) {
	release := filepath.Join(t.TempDir(), "release")
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\nwhile [ ! -e '"+release+"' ]; do sleep 0.02; done\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n")
	t.Setenv("SANDBOX_RUNTIME", "")
	t.Cleanup(func() { os.WriteFile(release, nil, 0o644) })
	l, err := d.logins.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	awaitStates(t, d, 1)
	if err := d.logins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	awaitStates(t, d, 2) // the login is cancelled now; an announcement of the earlier move must still say what that move was
	d.accountChanged("main", weblogin.Login{ID: l.ID, State: weblogin.CodeSent, Seq: 1 << 20})
	got := loginStates(t, d.hub)
	if got[len(got)-1] != "code_sent" {
		t.Fatalf("%v", got)
	}
}

func TestACancelledLoginSaysCancelledOnTheAccountsTopic(t *testing.T) {
	t.Parallel()
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\ncat > /dev/null\n")
	l, err := d.logins.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.logins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond) // the reaped child must not say a second end
	got := awaitStates(t, d, 2)
	if len(got) != 2 || got[0] != "waiting" || got[1] != "cancelled" {
		t.Fatalf("%v", got)
	}
}

// A login that prints its URL and exits at once moves twice in a breath; the two announcements are made on their own goroutines and must
// reach the topic in the order of the moves, so no login ends on a state it has left.
func TestTheTopicGetsTheMovesOfOneLoginInOrder(t *testing.T) {
	t.Parallel()
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\nexit 1\n")
	wordsOf := func() map[string][]string { // login id -> the states the topic said for it, in order
		rows, err := d.hub.Log.Since(0, []string{"accounts"}, "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		words := map[string][]string{}
		for _, e := range rows {
			var a struct {
				Login struct {
					ID    string `json:"login_id"`
					State string `json:"state"`
				}
			}
			if json.Unmarshal(e.Data, &a) != nil || a.Login.ID == "" {
				t.Fatalf("%s", e.Data)
			}
			words[a.Login.ID] = append(words[a.Login.ID], a.Login.State)
		}
		return words
	}
	ended := map[string]string{} // login id -> the state it ended in
	for i := 0; i < 60; i++ {
		d.logins.Start("main") // may refuse: the child can end before Start answers; the login is still the account's latest
		l := d.logins.Of("main")
		if l == nil {
			t.Fatal("no login recorded")
		}
		for {
			if now, _ := d.logins.ByID(l.ID); now.State != weblogin.Waiting && now.State != weblogin.CodeSent {
				ended[l.ID] = now.State
				break
			}
			runtime.Gosched()
		}
		for { // its end move has been announced
			if w := wordsOf()[l.ID]; len(w) > 0 && w[len(w)-1] == ended[l.ID] {
				break
			}
			runtime.Gosched()
		}
	}
	for id, words := range wordsOf() {
		for i, w := range words {
			if w != weblogin.Waiting && i != len(words)-1 {
				t.Fatalf("login %s: %v, a state after it ended", id, words)
			}
		}
		if words[len(words)-1] != ended[id] {
			t.Fatalf("login %s ended %s and the topic said %v", id, ended[id], words)
		}
	}
}

// An announcement made late, after one of a later move has gone out, is dropped: the topic never says an earlier state after a later one.
func TestAnAnnouncementOlderThanThePublishedOneIsDropped(t *testing.T) {
	t.Parallel()
	d := loginDaemon(t, "exit 0\n")
	d.accountChanged("main", weblogin.Login{ID: "a", State: weblogin.Failed, Seq: 2})
	d.accountChanged("main", weblogin.Login{ID: "a", State: weblogin.Waiting, Seq: 1})
	if got := loginStates(t, d.hub); len(got) != 1 || got[0] != weblogin.Failed {
		t.Fatalf("%v", got)
	}
}

// Start's Manager logs a login's end, and a failed login's reason reaches the accounts topic.
func TestAFailedLoginsReasonIsAnnouncedAndLogged(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\necho https://claude.example/oauth/authorize?state=abc\nsleep 0.2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ended := make(chan string, 1)
	d, err := Start(Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Auth: fakeAuth{}, Log: func(format string, args ...any) {
		if line := fmt.Sprintf(format, args...); strings.HasPrefix(line, "  login: ") {
			select {
			case ended <- line:
			default:
			}
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	d.logins.Lookup = func(string) (string, error) { return bin, nil }
	if _, err := d.logins.Start("main"); err != nil {
		t.Fatal(err)
	}
	const why = "the login command exited with an error"
	select {
	case line := <-ended:
		if line != "  login: main ended failed - "+why {
			t.Fatalf("logged %q", line)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the login's end was never logged")
	}
	rows, err := d.hub.Log.Since(0, []string{"accounts"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	var reasons []any
	for _, e := range rows {
		var a struct{ Login map[string]any }
		if err := json.Unmarshal(e.Data, &a); err != nil {
			t.Fatal(err)
		}
		reasons = append(reasons, a.Login["reason"])
	}
	if len(reasons) != 2 || reasons[0] != nil || reasons[1] != why {
		t.Fatalf("reasons %v", reasons)
	}
}

// An account added, and each move of its login, is told to AccountChanged, so its person's seats follow it at once.
func TestAnAccountAddedAndEachMoveOfItsLoginIsToldForItsSeats(t *testing.T) {
	t.Parallel()
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\ncat > /dev/null\n")
	told := make(chan string, 8)
	d.cfg.AccountChanged = func(account string) { told <- account }
	next := func(when string) {
		t.Helper()
		select {
		case a := <-told:
			if a != "main" {
				t.Fatalf("%s: told %q", when, a)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: not told", when)
		}
	}
	d.accountAdded("main")
	next("added")
	l, err := d.logins.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	next("the login waits")
	if err := d.logins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	next("cancelled")
}

// The login an account's action was begun for ends with it: done, or failed with why, and the row the accounts topic sends holds it.
func TestALoginsActionEndsWithTheLoginAndTheAccountRowSaysHow(t *testing.T) {
	release := filepath.Join(t.TempDir(), "release")
	d := loginDaemon(t, "echo https://claude.example/authorize?x=1\nwhile [ ! -e '"+release+"' ]; do sleep 0.02; done\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n")
	t.Setenv("SANDBOX_RUNTIME", "")
	t.Cleanup(func() { _ = os.WriteFile(release, nil, 0o644) })
	row, _, err := actions.Begin(d.db, actions.KindLogin, "main", "", "waiting", nil, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	l, err := d.logins.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Running {
		t.Fatalf("running while it waits: %+v", got)
	}
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	awaitStates(t, d, 2)
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Done || got.Said != "Logged in." {
		t.Fatalf("done with the login: %+v", got)
	}
	d.endLoginAction("main", weblogin.Login{ID: l.ID, State: weblogin.Failed, Reason: "late"}) // no action runs: the one that ended stays done
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Done {
		t.Fatalf("an ended action stays as it ended: %+v", got)
	}
	second, _, _ := actions.Begin(d.db, actions.KindLogin, "main", "", "waiting", nil, time.Now().Unix())
	d.endLoginAction("main", weblogin.Login{ID: "login-9", State: weblogin.Failed, Reason: "the browser sign-in timed out"})
	if got, _ := actions.Get(d.db, second.ID); got.State != actions.Failed || got.Said != "the browser sign-in timed out" {
		t.Fatalf("failed with why, as the person reads it: %+v", got)
	}
	d.endLoginAction("nobody", weblogin.Login{State: weblogin.Waiting}) // a login that has not ended ends nothing
}

// A GitHub connection ends with its login: the action is closed once the login is done, with why when it failed.
func TestAGitHubConnectionsActionEndsWithItsLogin(t *testing.T) {
	d := loginDaemon(t, "")
	t.Setenv("HOME", t.TempDir()) // the stand-in gh waits here for an authorization that never comes
	bin, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	d.ghLogins = &ghlogin.Manager{Home: d.cfg.Home, GH: bin}
	t.Cleanup(d.ghLogins.Close)
	row, _, err := actions.Begin(d.db, actions.KindGitHub, "p2", "", "waiting", nil, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	d.endGitHubAction("p2") // no login of theirs yet: nothing ends
	l, err := d.ghLogins.Start("p2")
	if err != nil {
		t.Fatal(err)
	}
	d.endGitHubAction("p2") // it waits: nothing ends
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Running {
		t.Fatalf("%+v", got)
	}
	if err := d.ghLogins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	d.endGitHubAction("p2")
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Cancelled || got.Said != "The GitHub login was cancelled." {
		t.Fatalf("%+v", got)
	}
}
