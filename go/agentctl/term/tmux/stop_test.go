package tmux

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
)

func TestStopListingEndsTheWaitForAStuckListing(t *testing.T) {
	stuck, err := filepath.Abs("testdata/stuck")
	if err != nil {
		t.Fatal(err)
	}
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("PATH", stuck+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STUCK_STARTED", started)
	t.Cleanup(func() { listingStop, stopListingOnce = make(chan struct{}), sync.Once{} })
	host := Tmux{Place: term.Place{Socket: "stuck-listing"}}
	listed := make(chan bool, 1)
	go func() {
		_, ok := host.ListPanes()
		listed <- ok
	}()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stand-in tmux did not start")
		}
	}
	StopListing()
	select {
	case ok := <-listed:
		if ok {
			t.Fatal("a listing given up on says it answered")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ListPanes still waits after StopListing")
	}
	// A tmux that answers is still read by the work in hand.
	answers, err := filepath.Abs("testdata/answers")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", answers+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, ok := host.ListPanes(); !ok {
		t.Fatal("a tmux that answers cannot say after StopListing")
	}
}
