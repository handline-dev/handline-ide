package term_test

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
)

var exitOverWork = []string{"earlier output", strings.Repeat("▔", 20), " Background work is running", "",
	" ❯ 1. Exit and stop tasks", "   2. Stay", "", " Enter to confirm · Esc to cancel"}

func TestStopWorkAndExitPressesEnterOnlyOnTheExitDialog(t *testing.T) {
	h := &fakeHost{screenAt: func(n int) []string {
		if n == 0 {
			return exitOverWork
		}
		return cleared
	}}
	outcome, title, why := newTerm(h).StopWorkAndExit("h")
	if outcome != term.Cleared || title != "Background work is running" || why != "" || len(h.sent) != 1 || h.sent[0] != "/true" {
		t.Fatalf("%q %q %q sent %v", outcome, title, why, h.sent)
	}

	// The wrong option highlighted: nothing is pressed.
	other := append([]string{}, exitOverWork...)
	other[4], other[5] = " ❯ 1. Stay", "   2. Exit and stop tasks"
	h = &fakeHost{screenAt: func(int) []string { return other }}
	outcome, _, why = newTerm(h).StopWorkAndExit("h")
	if outcome != term.NotPressed || !strings.Contains(why, "not 'Exit and stop tasks'") || len(h.sent) != 0 {
		t.Fatalf("%q %q sent %v", outcome, why, h.sent)
	}

	h = &fakeHost{screenAt: func(int) []string { return permissionPrompt }}
	if outcome, _, why = newTerm(h).StopWorkAndExit("h"); outcome != term.NotPressed || len(h.sent) != 0 {
		t.Fatalf("another dialog: %q %q sent %v", outcome, why, h.sent)
	}
}

func TestAvailableIsTheHosts(t *testing.T) {
	if !newTerm(&fakeHost{}).Available() {
		t.Fatal("the fake host is available")
	}
}
