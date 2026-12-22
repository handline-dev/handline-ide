package weblogin

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/testkill"
)

const fakeURL = "https://claude.example/oauth/authorize?state=abc"

// rig is a home with accounts main and other, and a Manager whose login command is the script a test gives.
type rig struct {
	t     *testing.T
	home  string
	m     *Manager
	timer *timers
	mu    sync.Mutex
	moved []string
	told  []string // the state each move announced
}

// timers hands out timer channels a test fires by duration.
type timers struct {
	mu   sync.Mutex
	chs  map[time.Duration]chan time.Time
	asks []time.Duration
}

func (ts *timers) wait(d time.Duration) <-chan time.Time {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.asks = append(ts.asks, d)
	return ts.chanOf(d)
}

func (ts *timers) chanOf(d time.Duration) chan time.Time {
	if ts.chs == nil {
		ts.chs = map[time.Duration]chan time.Time{}
	}
	ch, ok := ts.chs[d]
	if !ok {
		ch = make(chan time.Time, 1)
		ts.chs[d] = ch
	}
	return ch
}

func (ts *timers) fire(d time.Duration) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	ts.chanOf(d) <- time.Now()
}

func newRig(t *testing.T, script string) *rig {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("SANDBOX_RUNTIME", "") // a sandboxed process cannot tell if a credential is there, and an exit it cannot check is taken as done
	home := t.TempDir()
	for _, a := range []string{"main", "other"} {
		if err := os.MkdirAll(teamtest.AccountDir(t, home, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &rig{t: t, home: home, timer: &timers{}}
	r.m = &Manager{Home: home, Wait: r.timer.wait, Lookup: func(string) (string, error) { return bin, nil },
		Changed: func(a string, l Login) {
			r.mu.Lock()
			r.moved = append(r.moved, a)
			r.told = append(r.told, l.State)
			r.mu.Unlock()
		}}
	t.Cleanup(r.noneSurvive) // cleanups run last first: this one runs after Close
	testkill.OnEnd(t, r.m.Close)
	return r
}

// noneSurvive kills every login's process group until it is empty, whatever Signal a test stubbed in: a group killed while the script
// forks can miss the new child. A group still there after three seconds fails the test.
func (r *rig) noneSurvive() {
	r.m.mu.Lock()
	var pids []int
	for _, run := range r.m.byID {
		if run.pid > 0 {
			pids = append(pids, run.pid)
		}
	}
	r.m.mu.Unlock()
	for _, pid := range pids {
		for i := 0; i < 300 && syscall.Kill(-pid, 0) == nil; i++ {
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			time.Sleep(10 * time.Millisecond)
		}
		if syscall.Kill(-pid, 0) == nil {
			r.t.Errorf("process group %d outlived the test", pid)
		}
	}
}

func (r *rig) state(account string) string {
	if l := r.m.Of(account); l != nil {
		return l.State
	}
	return ""
}

// grandchild is the pid the login script's background process wrote, once it has: the script is then past its forks.
func (r *rig) grandchild(account string) int {
	for i := 0; i < 300; i++ {
		b, _ := os.ReadFile(filepath.Join(teamtest.AccountDir(r.t, r.home, account), ".claude", "grandchild"))
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid > 0 {
			return pid
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 0
}

func (r *rig) settles(account, want string) {
	r.t.Helper()
	for i := 0; i < 400; i++ {
		if r.state(account) == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.t.Fatalf("login of %s is %q, want %q", account, r.state(account), want)
}

// waitsOnStdin is a login that prints its URL, starts a grandchild that records its pid and then waits on stdin.
const waitsOnStdin = `echo "Open: ` + fakeURL + `"
echo "Paste code here if prompted >"
sleep 30 &
echo $! > "$CLAUDE_CONFIG_DIR/grandchild"
env | cut -d= -f1 | sort > "$CLAUDE_CONFIG_DIR/env"
cat > /dev/null
`

func TestStartAnswersTheURLAndOnlyThat(t *testing.T) {
	t.Setenv("DAEMON_ONLY_SECRET", "x")
	r := newRig(t, waitsOnStdin)
	l, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != fakeURL || l.State != Waiting || !strings.HasPrefix(l.ID, "login_") || !l.BrowserOpened {
		t.Fatalf("got %+v", l)
	}
	if got := r.m.Of("main"); got == nil || got.URL != fakeURL || got.ID != l.ID {
		t.Fatalf("Of = %+v", got)
	}
	dir := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude")
	var names string
	for i := 0; i < 200 && !strings.Contains(names, "CLAUDE_CONFIG_DIR"); i++ {
		b, _ := os.ReadFile(filepath.Join(dir, "env"))
		names = string(b)
		time.Sleep(10 * time.Millisecond)
	}
	if strings.Contains(names, "DAEMON_ONLY_SECRET") {
		t.Fatalf("the daemon's environment reached the child:\n%s", names)
	}
	for _, want := range []string{"PATH", "HOME", "CLAUDE_CONFIG_DIR", "USER", "LOGNAME"} {
		if !strings.Contains(names, want) {
			t.Errorf("child environment lacks %s:\n%s", want, names)
		}
	}
}

func TestSecondLoginOnTheAccountIsRefusedAndAnotherIsNot(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	var no *Refusal
	if _, err := r.m.Start("main"); !errors.As(err, &no) || !strings.Contains(no.Reason, "already logging in") {
		t.Fatalf("second login: %v", err)
	}
	if _, err := r.m.Start("other"); err != nil {
		t.Fatalf("another account: %v", err)
	}
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func TestCancelKillsTheGroupAndIsIdempotent(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	l, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	pid := r.grandchild("main")
	if pid == 0 || !alive(pid) {
		t.Fatalf("grandchild not running: %d", pid)
	}
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if got := r.state("main"); got != Cancelled {
		t.Fatalf("state %q", got)
	}
	for i := 0; i < 300 && alive(pid); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if alive(pid) {
		t.Fatal("the grandchild outlived the cancel: the group was not killed")
	}
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatalf("second cancel: %v", err)
	}
	if got := r.state("main"); got != Cancelled {
		t.Fatalf("after the child was reaped: %q", got)
	}
	if err := r.m.Cancel("login_nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown id: %v", err)
	}
	if got := r.m.Of("main"); got.URL != "" {
		t.Errorf("an ended login keeps its URL: %+v", got)
	}
	if _, err := r.m.Start("main"); err != nil {
		t.Fatalf("a new login after the cancel: %v", err)
	}
}

func TestNoURLWithinTwentySecondsKillsTheChild(t *testing.T) {
	r := newRig(t, "echo $$ > \"$CLAUDE_CONFIG_DIR/pid\"\nsleep 30\n")
	errc := make(chan error, 1)
	go func() { _, err := r.m.Start("main"); errc <- err }()
	// Fire only once the manager asked for the URL timer.
	for i := 0; i < 400; i++ {
		r.timer.mu.Lock()
		asked := len(r.timer.asks) > 0
		r.timer.mu.Unlock()
		if asked {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.timer.fire(URLWait)
	var no *Refusal
	if err := <-errc; !errors.As(err, &no) || !strings.Contains(no.Reason, "20 seconds") {
		t.Fatalf("got %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", "pid"))
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; i < 300 && pid > 0 && alive(pid); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if pid > 0 && alive(pid) {
		t.Fatal("the child outlived the timeout")
	}
	if got := r.state("main"); got != Failed {
		t.Fatalf("state %q", got)
	}
}

func TestMaxRunKillsTheLogin(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	r.grandchild("main")
	r.timer.fire(MaxRun)
	r.settles("main", Failed)
}

func TestExitWithTheCredentialIsDone(t *testing.T) {
	r := newRig(t, "echo "+fakeURL+"\nsleep 0.3\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n")
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	r.settles("main", Done)
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.moved) < 2 || r.moved[len(r.moved)-1] != "main" {
		t.Fatalf("the accounts topic was told %v", r.moved)
	}
	if len(r.told) != 2 || r.told[0] != Waiting || r.told[1] != Done {
		t.Fatalf("each move announces the state it made: %v", r.told)
	}
}

func TestExitWithoutTheCredentialOrWithAnErrorFails(t *testing.T) {
	t.Setenv("SANDBOX_RUNTIME", "") // a sandboxed process cannot tell, and an exit it cannot check is taken as done
	for name, script := range map[string]string{
		"no credential": "echo " + fakeURL + "\nsleep 0.2\n",
		"exit 1":        "echo " + fakeURL + "\nsleep 0.2\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\nexit 1\n",
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, script)
			if _, err := r.m.Start("main"); err != nil {
				t.Fatal(err)
			}
			r.settles("main", Failed)
		})
	}
}

func TestAFailedExitSaysWhatTheCommandSaid(t *testing.T) {
	for name, tc := range map[string]struct{ script, reason string }{
		"no subscription": {"echo " + fakeURL + "\nsleep 0.2\necho 'Error: Your account does not have an active Claude subscription.' >&2\nexit 1\n",
			"this needs a Claude Pro or Max subscription: get one at " + SubscriptionURL + ", then log in again (Error: Your account does not have an active Claude subscription.)"},
		"another error, its colour codes dropped": {"echo " + fakeURL + "\nsleep 0.2\necho 'boom: \033[31mtoken exchange failed' >&2\nexit 1\n",
			"the login command exited with an error: boom: token exchange failed"},
		"stdout only": {"echo " + fakeURL + "\nsleep 0.2\necho 'rate limited, try later'\nexit 1\n",
			"the login command exited with an error: rate limited, try later"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, tc.script)
			if _, err := r.m.Start("main"); err != nil {
				t.Fatal(err)
			}
			r.settles("main", Failed)
			if got := r.m.Of("main").Reason; got != tc.reason {
				t.Fatalf("%q", got)
			}
		})
	}
}

// logged is what the rig's Manager logs from now on.
func (r *rig) logged() func() []string {
	var mu sync.Mutex
	var lines []string
	r.m.Log = func(format string, args ...any) {
		mu.Lock()
		lines = append(lines, fmt.Sprintf(format, args...))
		mu.Unlock()
	}
	return func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), lines...) }
}

// eventually waits for ok to hold: Changed and Log run after the state that settles sees.
func (r *rig) eventually(what string, ok func() bool) {
	r.t.Helper()
	for i := 0; i < 400 && !ok(); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !ok() {
		r.t.Fatalf("never: %s", what)
	}
}

// A failure's reason shows in Of and ByID; its end is logged and announced once, even after a Cancel.
func TestAFailureSaysWhyAndItsEndIsLoggedOnce(t *testing.T) {
	r := newRig(t, "echo "+fakeURL+"\nsleep 0.2\nexit 1\n")
	lines := r.logged()
	l, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	r.settles("main", Failed)
	const why = "the login command exited with an error"
	if got, _ := r.m.ByID(l.ID); r.m.Of("main").Reason != why || got.Reason != why {
		t.Fatalf("Of %q, ByID %q", r.m.Of("main").Reason, got.Reason)
	}
	r.eventually("the end is logged and announced", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return len(lines()) == 1 && len(r.told) == 2
	})
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if got := lines(); len(got) != 1 || got[0] != "  login: main ended failed - "+why {
		t.Fatalf("logged %q", got)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.told) != 2 || r.told[1] != Failed {
		t.Fatalf("announced %v", r.told)
	}
}

// loginAs is a login that ends with a credential and the Anthropic account email in its config file.
func loginAs(email string) string {
	return "echo " + fakeURL + "\nsleep 0.2\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n" +
		`printf '{"oauthAccount":{"emailAddress":"` + email + `"}}' > "$CLAUDE_CONFIG_DIR/.claude.json"` + "\n"
}

func TestALoginToAnotherAnthropicAccountFails(t *testing.T) {
	for name, tc := range map[string]struct{ email, state, reason string }{
		"the recorded one": {"Main@example.com", Done, ""},
		"another's":        {"other@example.com", Failed, "logged in to a different Anthropic account than the one this account was set up with: the same Anthropic account as other"},
		"an unknown one":   {"new@example.com", Failed, "logged in to a different Anthropic account than the one this account was set up with"},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t, loginAs(tc.email))
			for acct, email := range map[string]string{"main": "main@example.com", "other": "other@example.com"} {
				if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, r.home, acct), "identity.json"), []byte(`{"id": "x", "email": "`+email+`"}`), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			active, err := team.AccountConfigDir(r.home, "main")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(active, 0o700); err != nil {
				t.Fatal(err)
			}
			writeFixture(t, filepath.Join(active, ".credentials.json"), "")
			writeFixture(t, filepath.Join(active, ".claude.json"), `{"oauthAccount":{"emailAddress":"main@example.com"}}`)
			writeFixture(t, filepath.Join(active, "login-marker"), "prior")
			r.m.Logout = func([]string, map[string]string) int { return 0 }
			login, err := r.m.Start("main")
			if err != nil {
				t.Fatal(err)
			}
			r.settles("main", tc.state)
			if !r.m.Settle(login.ID) {
				t.Fatal("the login did not settle")
			}
			assertMarker(t, active, "prior")
			if tc.state == Failed {
				got, err := team.AccountConfigDir(r.home, "main")
				if err != nil || got != active {
					t.Fatalf("wrong account displaced the active login: %s %v", got, err)
				}
				entries, err := os.ReadDir(filepath.Join(filepath.Dir(active), "logins"))
				if err != nil || len(entries) != 0 {
					t.Fatalf("wrong account's candidate stayed: %v %v", entries, err)
				}
			}
			if l := r.m.Of("main"); l.Reason != tc.reason {
				t.Fatalf("reason %q, want %q", l.Reason, tc.reason)
			}
		})
	}
}

func TestNoURLAtAllEndsTheStart(t *testing.T) {
	r := newRig(t, "echo nothing to open here\n")
	var no *Refusal
	if _, err := r.m.Start("main"); !errors.As(err, &no) {
		t.Fatalf("got %v", err)
	}
	if got := r.state("main"); got != Failed {
		t.Fatalf("state %q", got)
	}
}

func TestUnavailableVendorAndMissingCLI(t *testing.T) {
	r := newRig(t, "exit 0\n")
	if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, r.home, "other"), "vendor"), []byte("opencode\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var no *Refusal
	if _, err := r.m.Start("other"); !errors.As(err, &no) {
		t.Fatalf("opencode: %v", err)
	}
	r.m.Lookup = func(string) (string, error) { return "", errors.New("not found") }
	if _, err := r.m.Start("main"); !errors.As(err, &no) {
		t.Fatalf("no CLI: %v", err)
	}
}

func TestCloseKillsTheChildren(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	r.m.Close()
	if got := r.state("main"); got != Cancelled {
		t.Fatalf("state %q", got)
	}
	var no *Refusal
	if _, err := r.m.Start("other"); !errors.As(err, &no) {
		t.Fatalf("a closed manager started a login: %v", err)
	}
}

func TestCancelAfterTheEndSignalsNothing(t *testing.T) {
	r := newRig(t, "echo "+fakeURL+"\nsleep 0.2\n")
	var mu sync.Mutex
	var sent []int
	r.m.Signal = func(pid int, sig syscall.Signal) error {
		mu.Lock()
		sent = append(sent, pid)
		mu.Unlock()
		return syscall.Kill(-pid, sig)
	}
	l, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	r.settles("main", Failed) // exits 0 without a credential
	for i := 0; i < 200; i++ {
		r.m.mu.Lock()
		reaped := r.m.byID[l.ID].reaped
		r.m.mu.Unlock()
		if reaped {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != 0 {
		t.Fatalf("a login that ended was signalled: %v", sent)
	}
}

func TestTheCapEndsTheLoginAtOnceEvenWhileAGrandchildHoldsStdout(t *testing.T) {
	// The signal is lost here, as when a grandchild holds the pipe: the login must end by the cap, not by the reaper.
	r := newRig(t, waitsOnStdin)
	var mu sync.Mutex
	killed := 0
	r.m.Signal = func(pid int, sig syscall.Signal) error { mu.Lock(); killed++; mu.Unlock(); return nil }
	login, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	r.grandchild("main")
	r.timer.fire(MaxRun)
	r.settles("main", Failed)
	for i := 0; i < 200; i++ {
		mu.Lock()
		n := killed
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	signalsSent := killed
	mu.Unlock()
	if signalsSent < 1 {
		t.Fatalf("signals sent: %d", signalsSent)
	}
	if _, err := r.m.Start("main"); err == nil {
		t.Fatal("a second login started while the capped login could still write")
	}
	r.m.mu.Lock()
	pid := r.m.byID[login.ID].pid
	r.m.mu.Unlock()
	if err := syscall.Kill(-pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	if !r.m.Settle(login.ID) {
		t.Fatal("the capped login did not settle after its process group stopped")
	}
	if _, err := r.m.Start("main"); err != nil {
		t.Fatalf("a new login after the capped child was reaped: %v", err)
	}
}

func TestAChildThatDiesAtOnceDoesNotAnswerWaiting(t *testing.T) {
	r := newRig(t, "echo "+fakeURL+"\n")
	for i := 0; i < 20; i++ {
		l, err := r.m.Start("main")
		if err == nil && l.State != Waiting {
			t.Fatalf("answered %+v", l)
		}
		r.settles("main", Failed)
	}
}

// An account with no Anthropic account recorded records the one its first good login is to.
func TestAGoodLoginRecordsTheAnthropicAccountWhenNoneIs(t *testing.T) {
	r := newRig(t, loginAs("main@example.com"))
	lines := r.logged()
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	r.settles("main", Done)
	r.eventually("the end is logged", func() bool { return len(lines()) == 1 })
	if got := lines(); got[0] != "  login: main ended done" {
		t.Fatalf("logged %q", got)
	}
	b, err := os.ReadFile(filepath.Join(teamtest.AccountDir(t, r.home, "main"), "identity.json"))
	if err != nil || string(b) != `{"email":"main@example.com"}` {
		t.Fatalf("identity.json %q %v", b, err)
	}
}

// A stalled account whose credential a tick has just read ends its login done: the end reads the new credential, not the cached stamp.
func TestALoginEndsAStallTheCacheHasJustSeen(t *testing.T) {
	r := newRig(t, "echo "+fakeURL+"\nsleep 0.2\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n")
	cred := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", ".credentials.json")
	if err := os.MkdirAll(filepath.Dir(cred), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cred, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	hourAgo := time.Now().Add(-time.Hour)
	if err := os.Chtimes(cred, hourAgo, hourAgo); err != nil {
		t.Fatal(err)
	}
	accts := team.Accounts{Home: r.home}
	if _, err := accts.StallAccount("main", "authentication_failed", "test", time.Now()); err != nil {
		t.Fatal(err)
	}
	if accts.Stalled("main") == nil { // and the old stamp is cached
		t.Fatal("not stalled")
	}
	if _, err := r.m.Start("main"); err != nil {
		t.Fatal(err)
	}
	r.settles("main", Done)
}

// A kill that misses the group (macOS's killpg can miss a process being forked, which then holds stdout) is sent again until the child
// is reaped, so a cancelled login settles.
func TestAKillThatMissesIsSentAgainUntilTheChildIsReaped(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	var mu sync.Mutex
	sent := 0
	r.m.Signal = func(pid int, sig syscall.Signal) error {
		mu.Lock()
		sent++
		first := sent == 1
		mu.Unlock()
		if first {
			return nil // lost, as the forked process's was
		}
		return syscall.Kill(-pid, sig)
	}
	l, err := r.m.Start("main")
	if err != nil {
		t.Fatal(err)
	}
	r.grandchild("main")
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if !r.m.Settle(l.ID) {
		t.Fatal("a cancel whose first kill was lost never settled")
	}
	mu.Lock()
	defer mu.Unlock()
	if sent < 2 {
		t.Fatalf("signals sent: %d", sent)
	}
}
