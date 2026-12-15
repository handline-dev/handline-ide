package runner

import (
	"path/filepath"
	"testing"
	"time"
)

// A simctl that never answers (a hung CoreSimulatorService) holds the heartbeat no longer than the probe wait: the beat says Xcode with
// no simulators, and what it has is kept until the next look.
func TestAHungSimctlDoesNotHoldWhatTheMachineHas(t *testing.T) {
	stubs, err := filepath.Abs("testdata/hungsimctl")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", stubs)
	r := &Runner{cfg: Config{AccountsHome: t.TempDir(), Waits: Waits{Probe: 200 * time.Millisecond}}}
	start := time.Now()
	h := r.has()
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("has took %v", took)
	}
	if !h.Xcode || len(h.Simulators) != 0 {
		t.Fatalf("has = %+v, want Xcode and no simulators", h)
	}
	if r.hasKept.at.IsZero() {
		t.Fatal("what the machine has was not kept until the next look")
	}
}
