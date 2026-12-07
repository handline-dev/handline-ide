package runner

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/sim/simtest"
)

// An agent's simulator here stays while it has a session here and for the grace after the last one, then shuts down.
func TestARunnerShutsDownTheSimulatorsOfAnAgentWithNoSessionPastTheGrace(t *testing.T) {
	e, shut := simtest.Devices(t, "live", "gone")
	r, err := Start(Config{Home: t.TempDir(), Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{},
		HL: filepath.Join(t.TempDir(), "hl"), Log: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.mu.Lock()
	r.sessions["live"] = session{Handle: "%1"}
	r.mu.Unlock()

	at := time.Unix(100000, 0)
	r.sweepDevices(e, at)
	r.sweepDevices(e, at.Add(devicesGrace-time.Second))
	if got := shut(); len(got) != 0 {
		t.Fatalf("shut down within the grace: %v", got)
	}
	r.sweepDevices(e, at.Add(devicesGrace))
	if got := shut(); !slices.Equal(got, []string{"gone"}) {
		t.Fatalf("shut down: %v", got)
	}
}
