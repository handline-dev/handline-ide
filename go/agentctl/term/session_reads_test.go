package term_test

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
)

var exitOverWork = []string{"earlier output", strings.Repeat("▔", 20), " Background work is running", "",
	" ❯ 1. Exit and stop tasks", "   2. Stay", "", " Enter to confirm · Esc to cancel"}

type countingHost struct {
	fakeHost
	reads int
}

func (c *countingHost) ReadScreen(h string, n int) *term.Screen {
	c.reads++
	return c.fakeHost.ReadScreen(h, n)
}

func TestAScreenReadIsCachedAndANewerOneIsAskedForByNotBefore(t *testing.T) {
	h := &countingHost{fakeHost: fakeHost{screenAt: func(int) []string { return exitOverWork }}}
	tm := newTerm(&h.fakeHost)
	tm.Backend = h
	first := tm.ScreenBlockerCached("h", time.Time{})
	if first == nil || first.Kind != term.Modal || h.reads != 1 {
		t.Fatalf("first read %+v reads %d", first, h.reads)
	}
	tm.ScreenBlockerCached("h", time.Time{})
	tm.ScreenBlockerCached("h", time.Now().Add(-time.Hour))
	if h.reads != 1 {
		t.Fatalf("a cached read within the TTL read again: %d", h.reads)
	}
	// A fact that began after the cached read cannot be answered by it.
	tm.ScreenBlockerCached("h", time.Now().Add(time.Hour))
	if h.reads != 2 {
		t.Fatalf("a read older than notBefore answered: %d", h.reads)
	}
	// Another handle, another Term: separate entries.
	tm.ScreenBlockerCached("other", time.Time{})
	if h.reads != 3 {
		t.Fatalf("reads %d", h.reads)
	}
}

func TestAvailableIsTheHosts(t *testing.T) {
	if !newTerm(&fakeHost{}).Available() {
		t.Fatal("the fake host is available")
	}
}
