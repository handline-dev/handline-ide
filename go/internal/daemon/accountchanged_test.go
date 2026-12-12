package daemon

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/termlogin"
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
		states = append(states, a.Login.State)
	}
	return
}

// loginWindows is a terminal host whose windows a test closes; Cred is a credential it moves.
type loginWindows struct {
	mu   sync.Mutex
	open map[string]bool
	n    int
	cred bool
}

func (w *loginWindows) CreateRun(_, _, _, _, _ string, _ bool) (string, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.n++
	h := fmt.Sprintf("%%%d", w.n)
	w.open[h] = true
	return h, ""
}

func (w *loginWindows) CloseTerminal(h string, _ bool) (bool, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open, h)
	return true, ""
}

func (w *loginWindows) ListTerminals() map[string]bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return maps.Clone(w.open)
}

func (w *loginWindows) closeAll() {
	w.mu.Lock()
	defer w.mu.Unlock()
	clear(w.open)
}

func (w *loginWindows) Cred(string, string) (bool, bool, *float64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cred, true, nil
}

func (w *loginWindows) logIn() { w.mu.Lock(); w.cred = true; w.mu.Unlock() }

func opener(w *loginWindows) termlogin.Opener {
	return termlogin.Opener{Host: w, Every: time.Millisecond, Grace: time.Millisecond, Cred: w.Cred}
}

func loginDaemon(t *testing.T) (*Daemon, *loginWindows) {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "main"), 0o755); err != nil {
		t.Fatal(err)
	}
	db, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	d := &Daemon{db: db, cfg: Config{Home: home, Log: func(string, ...any) {}}, hub: stream.NewHub()}
	w := &loginWindows{open: map[string]bool{}}
	d.logins = newLogins(d.cfg)
	d.logins.Local = opener(w)
	d.hub.Log = &stream.Log{DB: db}
	d.logins.Changed = d.accountChanged
	t.Cleanup(d.logins.Close)
	return d, w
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
	d, w := loginDaemon(t)
	if _, err := d.logins.Start("main", ""); err != nil {
		t.Fatal(err)
	}
	if got := awaitStates(t, d, 1); got[0] != "waiting" {
		t.Fatalf("%v", got)
	}
	w.logIn()
	got := awaitStates(t, d, 2)
	if got[0] != "waiting" || got[1] != "done" {
		t.Fatalf("%v", got)
	}
}

// What an account.changed says is the state of the move that announced it, not the state the login has when the announcement is made.
func TestAnAnnouncementSaysTheStateOfItsMoveNotTheLoginsStateNow(t *testing.T) {
	d, _ := loginDaemon(t)
	l, err := d.logins.Start("main", "")
	if err != nil {
		t.Fatal(err)
	}
	awaitStates(t, d, 1)
	if err := d.logins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	awaitStates(t, d, 2) // the login is cancelled now; an announcement of the earlier move must still say what that move was
	d.accountChanged("main", termlogin.Login{ID: l.ID, State: termlogin.Waiting, Seq: 1 << 20})
	got := loginStates(t, d.hub)
	if got[len(got)-1] != "waiting" {
		t.Fatalf("%v", got)
	}
}

func TestACancelledLoginSaysCancelledOnTheAccountsTopic(t *testing.T) {
	d, w := loginDaemon(t)
	l, err := d.logins.Start("main", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.logins.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	w.logIn()
	time.Sleep(50 * time.Millisecond) // a credential after the cancel must not say a second end
	got := awaitStates(t, d, 2)
	if len(got) != 2 || got[0] != "waiting" || got[1] != "cancelled" || len(w.ListTerminals()) != 0 {
		t.Fatalf("%v %v", got, w.ListTerminals())
	}
}

// A login whose window closes at once moves twice in a breath; the announcements must reach the topic in the order of the moves, so no
// login ends on a state it has left.
func TestTheTopicGetsTheMovesOfOneLoginInOrder(t *testing.T) {
	d, w := loginDaemon(t)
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
	for i := 0; i < 30; i++ {
		l, err := d.logins.Start("main", "")
		if err != nil {
			t.Fatal(err)
		}
		w.closeAll()
		for {
			if now, _ := d.logins.ByID(l.ID); now.State != termlogin.Waiting {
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
			if w != termlogin.Waiting && i != len(words)-1 {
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
	d, _ := loginDaemon(t)
	d.accountChanged("main", termlogin.Login{ID: "a", State: termlogin.Failed, Seq: 2})
	d.accountChanged("main", termlogin.Login{ID: "a", State: termlogin.Waiting, Seq: 1})
	if got := loginStates(t, d.hub); len(got) != 1 || got[0] != termlogin.Failed {
		t.Fatalf("%v", got)
	}
}

// Start's Manager logs a login's end, and a failed login's reason reaches the accounts topic.
func TestAFailedLoginsReasonIsAnnouncedAndLogged(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "main"), 0o755); err != nil {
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
	w := &loginWindows{open: map[string]bool{}}
	d.logins.Local = opener(w)
	if _, err := d.logins.Start("main", ""); err != nil {
		t.Fatal(err)
	}
	w.closeAll()
	const why = "the login window closed before the login was finished"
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
