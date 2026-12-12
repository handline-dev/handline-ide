package termlogin

import (
	"sync"
	"testing"
	"time"
)

type host struct {
	mu     sync.Mutex
	open   map[string]bool
	closed []string
}

func (h *host) CreateRun(_, _, _, _, _ string, _ bool) (string, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.open["%1"] = true
	return "%1", ""
}

func (h *host) CloseTerminal(handle string, _ bool) (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.open, handle)
	h.closed = append(h.closed, handle)
	return true, ""
}

func (h *host) ListTerminals() map[string]bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := map[string]bool{}
	for k := range h.open {
		out[k] = true
	}
	return out
}

func (h *host) gone() {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.open, "%1")
}

// cred is a credential a test moves: whether it is there, and when it last changed (0: cannot be told).
type cred struct {
	mu sync.Mutex
	in bool
	at float64
}

func (c *cred) set(in bool, at float64) { c.mu.Lock(); c.in, c.at = in, at; c.mu.Unlock() }

func (c *cred) read(string, string) (bool, bool, *float64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.at == 0 {
		return c.in, true, nil
	}
	at := c.at
	return c.in, true, &at
}

func open(t *testing.T, c *cred, most time.Duration) (*host, <-chan bool, func()) {
	t.Helper()
	h := &host{open: map[string]bool{}}
	ended := make(chan bool, 2)
	handle, stop, why := Opener{Host: h, Every: time.Millisecond, Max: most, Grace: time.Millisecond, Cred: c.read}.Open("claude", t.TempDir(), "Log in main", "login:x",
		func(done bool) { ended <- done })
	if handle != "%1" {
		t.Fatalf("no window: %s", why)
	}
	return h, ended, stop
}

func wait(t *testing.T, ended <-chan bool) bool {
	t.Helper()
	select {
	case done := <-ended:
		return done
	case <-time.After(5 * time.Second):
		t.Fatal("the login never ended")
	}
	return false
}

func TestALoginEndsDoneWhenTheCredentialComesAndClosesItsWindow(t *testing.T) {
	c := &cred{}
	h, ended, _ := open(t, c, time.Hour)
	time.Sleep(20 * time.Millisecond)
	c.set(true, 0)
	if !wait(t, ended) {
		t.Fatal("not done")
	}
	time.Sleep(10 * time.Millisecond)
	if h.ListTerminals()["%1"] || len(h.closed) != 1 {
		t.Fatalf("the window stays: %v", h.closed)
	}
}

func TestALoginAgainEndsOnlyWhenTheCredentialChanges(t *testing.T) {
	c := &cred{in: true, at: 100}
	h, ended, _ := open(t, c, time.Hour)
	time.Sleep(20 * time.Millisecond)
	select {
	case <-ended:
		t.Fatal("the old credential ended the login")
	default:
	}
	c.set(true, 200)
	if !wait(t, ended) || h.ListTerminals()["%1"] {
		t.Fatal("a new credential did not end it")
	}
}

func TestALoginWhoseWindowGoesFailsAndOneLeftOpenIsClosedAtMax(t *testing.T) {
	h, ended, _ := open(t, &cred{}, time.Hour)
	h.gone()
	if wait(t, ended) {
		t.Fatal("a closed window is not a login")
	}
	h, ended, _ = open(t, &cred{}, 30*time.Millisecond)
	if wait(t, ended) {
		t.Fatal("a window left open is not a login")
	}
	time.Sleep(10 * time.Millisecond)
	if h.ListTerminals()["%1"] {
		t.Fatal("the window stays after max")
	}
}

func TestStopClosesTheWindowAndTellsNothing(t *testing.T) {
	c := &cred{}
	h, ended, stop := open(t, c, time.Hour)
	stop()
	stop()
	c.set(true, 0)
	time.Sleep(30 * time.Millisecond)
	select {
	case <-ended:
		t.Fatal("a stopped login was told ended")
	default:
	}
	if len(h.closed) != 1 {
		t.Fatalf("%v", h.closed)
	}
}

func TestCommandSetsTheConfigFolderAndQuotesIt(t *testing.T) {
	if got := Command("claude", "/x/it's here"); got != `CLAUDE_CONFIG_DIR='/x/it'\''s here' 'claude' '/login'; exit 0` {
		t.Fatal(got)
	}
}

// A credential that cannot be told at the start may be there already: only a change of its time ends the login done.
func TestACredentialUnknownAtTheStartCountsOnlyOnceItsTimeMoves(t *testing.T) {
	c := &cred{}
	unknown := true
	read := func(v, d string) (bool, bool, *float64) {
		c.mu.Lock()
		first := unknown
		unknown = false
		c.mu.Unlock()
		if first {
			return false, false, nil
		}
		return c.read(v, d)
	}
	h := &host{open: map[string]bool{}}
	ended := make(chan bool, 2)
	Opener{Host: h, Every: time.Millisecond, Max: time.Hour, Grace: time.Millisecond, Cred: read}.Open("claude", t.TempDir(), "t", "login:x",
		func(done bool) { ended <- done })
	c.set(true, 0)
	time.Sleep(20 * time.Millisecond)
	select {
	case <-ended:
		t.Fatal("a credential with no time moved ended it")
	default:
	}
	c.set(true, 300)
	if !wait(t, ended) {
		t.Fatal("not done")
	}
}
