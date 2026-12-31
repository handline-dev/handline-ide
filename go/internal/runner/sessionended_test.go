package runner

import (
	"testing"
	"time"
)

// A session whose pane holds nothing is called ended only after bareGrace.
func TestASessionBareForAMinuteIsEnded(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir(), Term: &fakeTerm{}}}
	s := session{Handle: "%9"}
	start := time.Now()
	if r.sessionEnded("a1", s, start) {
		t.Fatal("ended on the first sighting")
	}
	if r.sessionEnded("a1", s, start.Add(bareGrace-time.Second)) {
		t.Fatal("ended inside the grace")
	}
	if !r.sessionEnded("a1", s, start.Add(bareGrace)) {
		t.Fatal("not ended after the grace with nothing in the pane")
	}
}
