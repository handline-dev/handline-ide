package term_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/term"
)

// hostBackend is a backend with a host: it shows a screen, lists its terminals and records what is typed and respawned.
type hostBackend struct {
	mu      sync.Mutex
	screen  func(sent int) []string
	live    map[string]bool
	sent    []string
	respawn []string
	closed  []string
	waited  int
}

func (h *hostBackend) Name() string                                   { return "fake" }
func (h *hostBackend) Available() bool                                { return true }
func (h *hostBackend) ListTerminals() map[string]bool                 { return h.live }
func (h *hostBackend) WaitIdle(string, int, func([]string) bool) bool { h.waited++; return true }
func (h *hostBackend) ReadScreen(string, int) *term.Screen {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.screen == nil {
		return nil
	}
	return &term.Screen{Tail: h.screen(len(h.sent)), Source: "screen"}
}
func (h *hostBackend) Send(_, text string, enter bool) (bool, string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent = append(h.sent, fmt.Sprintf("%s/%v", text, enter))
	return true, ""
}
func (h *hostBackend) CreateTerminal(string, string, string, string) (string, string) {
	return "%1", ""
}
func (h *hostBackend) CloseTerminal(handle string, _ bool) (bool, string) {
	h.closed = append(h.closed, handle)
	return true, ""
}
func (h *hostBackend) RespawnTerminal(handle string) (bool, string) {
	h.respawn = append(h.respawn, fmt.Sprintf("%s after %d sends", handle, len(h.sent)))
	return true, ""
}

func hostTerm(h *hostBackend) *term.Term {
	t := term.New(h, claudecode.ScreenFor)
	var now time.Time
	t.Now = func() time.Time { return now }
	t.Sleep = func(d time.Duration) { now = now.Add(d) }
	return t
}

var composer = []string{rule, "│ > │", rule, "  ? for shortcuts"}

func TestARelaunchTypesTheLineThenItsEnterAndAsksWhetherAnythingStarted(t *testing.T) {
	shell := []string{"~/work $ "}
	h := &hostBackend{live: map[string]bool{"%1": true}, screen: func(int) []string { return shell }}
	ok, why := hostTerm(h).Relaunch("%1", "hl launch alice", func() bool { return true })
	if !ok || strings.Join(h.sent, ",") != "hl launch alice/false,/true" {
		t.Fatalf("%v %q %q", ok, why, h.sent)
	}
	h = &hostBackend{live: map[string]bool{"%1": true}, screen: func(int) []string { return shell }}
	ok, why = hostTerm(h).Relaunch("%1", "hl launch alice", func() bool { return false })
	if ok || !strings.Contains(why, "no session started") || !strings.Contains(why, "the terminal is alive (screen: ~/work $)") {
		t.Fatalf("%v %q", ok, why)
	}
	// the launch is done once its session is drawn: a first turn that keeps the screen busy is not waited out
	turn := append([]string{"✻ Working… (esc to interrupt)"}, composer...)
	h = &hostBackend{live: map[string]bool{"%1": true}, screen: func(n int) []string {
		if n < 2 {
			return shell
		}
		return turn
	}}
	if ok, why := hostTerm(h).Relaunch("%1", "hl launch alice", func() bool { return true }); !ok || h.waited != 0 {
		t.Fatalf("%v %q, waited for idle %d times", ok, why, h.waited)
	}
	// a session already drawn there is neither ended nor typed at
	h = &hostBackend{live: map[string]bool{"%1": true}, screen: func(int) []string { return composer }}
	if ok, why := hostTerm(h).Relaunch("%1", "hl launch alice", nil); ok || len(h.sent) != 0 || len(h.respawn) != 0 || !strings.Contains(why, "a session is on the terminal's screen") {
		t.Fatalf("%v %q %q", ok, why, h.sent)
	}
}

// A CLI from an earlier launch that has no session (Codex's sign-in menu, Claude Code's first-run step) would take the launch line as
// keys. Whatever it draws, the terminal's shell is restarted before the line is typed.
// A screen that cannot be read may be a runner's Chat session, which has none to show: its shell is not restarted.
func TestARelaunchOfAScreenThatCannotBeReadEndsNothing(t *testing.T) {
	h := &hostBackend{live: map[string]bool{"%1": true}}
	ok, why := hostTerm(h).Relaunch("%1", "hl launch alice", nil)
	if ok || len(h.respawn) != 0 || len(h.sent) != 0 || !strings.Contains(why, "cannot be read") {
		t.Fatalf("%v %q respawn %q sent %q", ok, why, h.respawn, h.sent)
	}
}

func TestARelaunchRestartsTheShellBeforeItTypes(t *testing.T) {
	for _, left := range [][]string{
		{"  Sign in with ChatGPT", "  Sign in with Device Code"},
		{" Let's get started.", "  Syntax theme: Monokai Extended (ctrl+t to disable)"},
		{"~/work $ "},
	} {
		h := &hostBackend{live: map[string]bool{"%1": true}, screen: func(int) []string { return left }}
		hostTerm(h).Relaunch("%1", "hl launch alice", func() bool { return false })
		if strings.Join(h.respawn, ",") != "%1 after 0 sends" || strings.Join(h.sent, ",") != "hl launch alice/false,/true" {
			t.Fatalf("%q: respawn %q sent %q", left, h.respawn, h.sent)
		}
	}
}
