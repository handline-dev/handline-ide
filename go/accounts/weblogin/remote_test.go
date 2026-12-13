package weblogin

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
)

// machine is another machine as Remote reaches it: a Manager of its own on the same home, which starts logins by StartIn as a runner does.
type machine struct {
	m       *Manager
	mu      sync.Mutex
	asked   []string // the calls made of it
	refuse  error    // what Start answers instead, when set
	forgets bool     // State knows no login: the machine restarted
}

func (x *machine) note(call string) { x.mu.Lock(); x.asked = append(x.asked, call); x.mu.Unlock() }

func (x *machine) Start(node, account, vendor string) (Login, error) {
	x.note("start " + node)
	if x.refuse != nil {
		return Login{}, x.refuse
	}
	dir, err := team.AccountConfigDir(x.m.Home, account)
	if err != nil {
		return Login{}, err
	}
	return x.m.StartIn(account, vendor, dir)
}

func (x *machine) Code(_, id, code string) error { x.note("code"); return x.m.SendCode(id, code) }

func (x *machine) Cancel(_, id string) error { x.note("cancel"); return x.m.Cancel(id) }

func (x *machine) State(_, id string) (Login, error) {
	x.mu.Lock()
	forgets := x.forgets
	x.mu.Unlock()
	l, ok := x.m.ByID(id)
	if forgets || !ok {
		return Login{}, ErrUnknown
	}
	return Login{ID: id, State: l.State, Reason: l.Reason}, nil
}

func (x *machine) calls() string { x.mu.Lock(); defer x.mu.Unlock(); return strings.Join(x.asked, ", ") }

func remoteRig(t *testing.T, script string) (*rig, *machine) {
	r := newRig(t, script)
	x := &machine{m: &Manager{Home: t.TempDir(), Lookup: r.m.Lookup}}
	t.Cleanup(x.m.Close)
	r.m.Self, r.m.Remote, r.m.Every = "n0", x, 10*time.Millisecond
	return r, x
}

// A login asked for on another machine runs there: its URL comes back under this daemon's own id, the code goes on to it, and the login
// ends here as it ended there. One asked for on this machine's own id runs here.
func TestALoginOnAnotherMachineRunsThereAndEndsHereAsThere(t *testing.T) {
	r, x := remoteRig(t, takesACode)
	l, err := r.m.StartOn("main", "n2")
	if err != nil {
		t.Fatal(err)
	}
	if l.URL != fakeURL || l.Machine != "n2" || l.State != Waiting {
		t.Fatalf("%+v", l)
	}
	if got := r.m.Of("main"); got.Machine != "n2" {
		t.Fatalf("Of = %+v", got)
	}
	if err := r.m.SendCode(l.ID, "abc-123"); err != nil {
		t.Fatal(err)
	}
	r.settles("main", Done)
	dir, _ := team.AccountConfigDir(x.m.Home, "main")
	if b, _ := os.ReadFile(filepath.Join(dir, "got")); strings.TrimSpace(string(b)) != "abc-123" {
		t.Fatalf("the machine's login read %q", b)
	}
	if got := x.calls(); got != "start n2, code" {
		t.Fatalf("asked of the machine: %s", got)
	}
	here, err := r.m.StartOn("other", "n0")
	if err != nil || here.Machine != "" {
		t.Fatalf("a login on this machine's own id: %+v %v", here, err)
	}
	if got := x.calls(); got != "start n2, code" {
		t.Fatalf("a login here asked the machine: %s", got)
	}
}

// A cancel here ends the login there; a machine that refuses tells its reason, and one that no longer knows the login fails it.
func TestALoginOnAnotherMachineIsCancelledThereRefusedAndLost(t *testing.T) {
	r, x := remoteRig(t, waitsOnStdin)
	l, err := r.m.StartOn("main", "n2")
	if err != nil {
		t.Fatal(err)
	}
	if err := r.m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if r.state("main") != Cancelled || !strings.Contains(x.calls(), "cancel") {
		t.Fatalf("state %s, asked %s", r.state("main"), x.calls())
	}
	for i := 0; i < 300 && x.m.Of("main").State != Cancelled; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if got := x.m.Of("main").State; got != Cancelled {
		t.Fatalf("the login there is %s", got)
	}

	x.refuse = &Refusal{"box is offline: log in there once it is back"}
	var no *Refusal
	if _, err := r.m.StartOn("main", "n2"); !errors.As(err, &no) || no.Reason != "box is offline: log in there once it is back" {
		t.Fatalf("%v", err)
	}
	if got := r.m.Of("main"); got.State != Failed || got.Reason != no.Reason {
		t.Fatalf("a refused login: %+v", got)
	}

	x.refuse = nil
	if _, err := r.m.StartOn("main", "n2"); err != nil {
		t.Fatal(err)
	}
	x.mu.Lock()
	x.forgets = true
	x.mu.Unlock()
	r.settles("main", Failed)
	if got := r.m.Of("main").Reason; got != "the machine lost the login: it restarted" {
		t.Fatal(got)
	}
}

// Without a way to other machines a login there is refused; a login that does not end there is failed after MaxRun and a minute.
func TestALoginOnAnotherMachineWithNoRunnersOrNoEnd(t *testing.T) {
	r := newRig(t, waitsOnStdin)
	var no *Refusal
	if _, err := r.m.StartOn("main", "n2"); !errors.As(err, &no) {
		t.Fatalf("%v", err)
	}
	r, x := remoteRig(t, waitsOnStdin)
	if _, err := r.m.StartOn("main", "n2"); err != nil {
		t.Fatal(err)
	}
	r.timer.fire(MaxRun + time.Minute)
	r.settles("main", Failed)
	for i := 0; i < 300 && !strings.Contains(x.calls(), "cancel"); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(x.calls(), "cancel") {
		t.Fatalf("the login there was left running: %s", x.calls())
	}
}
