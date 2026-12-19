package runner

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
)

// windowTerm is a host with one shell window beside an agent, %5, whose command prints out.
type windowTerm struct {
	*fakeTerm
	out  []string
	dead bool
	gone bool // %5 closed
}

func (w *windowTerm) CreateShell(string, string, string) (string, string) { return "", "no" }
func (w *windowTerm) PaneShell(h string) (string, bool) {
	if h == "%5" {
		return "bob", true
	}
	return "", true
}
func (w *windowTerm) ListTerminals() map[string]bool {
	if w.gone {
		return map[string]bool{"%1": true}
	}
	return map[string]bool{"%1": true, "%5": true}
}
func (w *windowTerm) CreateRun(string, string, string, string, string, string, bool) (string, string) {
	return "", "no"
}
func (w *windowTerm) PaneRuns() map[string]term.PaneRun {
	return map[string]term.PaneRun{"%5": {Tag: "t", Dead: w.dead}}
}
func (w *windowTerm) RunOutput(string, int) []string { return w.out }

// A file the master sends on for a window here is kept in this machine's drops folder, masked in what the window's output says, and
// removed when the window closes; the sweep keeps one whose command ended until its window is gone. An agent's session takes no drop.
func TestADropOnAWindowHere(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	tm := &windowTerm{fakeTerm: &fakeTerm{}}
	r, err := Start(Config{Home: home, Term: tm, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	drop := func(handle string) (string, error) {
		got, err := r.serve("runner.drop", map[string]any{"handle": handle, "name": "AuthKey.p8", "bytes": json.Number("19"), "data": "ZmFrZSBrZXkgdGV4dCwgbGluZQ=="})
		if err != nil {
			return "", err
		}
		p, _ := got.(map[string]any)["path"].(string)
		return p, nil
	}
	if _, err := drop("%1"); err == nil {
		t.Fatal("an agent's session took a drop")
	}
	p, err := drop("%5")
	if b, _ := os.ReadFile(p); err != nil || string(b) != "fake key text, line" || !strings.HasPrefix(p, r.drops.Dir) {
		t.Fatalf("kept at %q: %q %v", p, b, err)
	}
	tm.out = []string{"fake key text, line", "sent"}
	got, _ := r.serve("runner.run.output", map[string]any{"handle": "%5", "rows": 5})
	if rows := got.(map[string]any)["rows"].([]string); strings.Contains(strings.Join(rows, "\n"), "fake key text") || rows[1] != "sent" {
		t.Fatalf("output: %q", rows)
	}
	if _, err := r.serve("runner.window.close", map[string]any{"handle": "%5"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("a closed window's drop stays")
	}
	p, _ = drop("%5")
	tm.dead = true
	r.sweepDrops()
	if _, err := os.Stat(p); err != nil {
		t.Fatal("the drop of a command that ended went before the master read its output")
	}
	tm.gone = true
	r.sweepDrops()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("the drop of a window gone stays")
	}
}
