package lifecycle

import (
	"slices"
	"testing"
)

// Every launch asks the vendor for no reminder after quiet turns, and for a lean prompt.
func TestTheLaunchAsksForNoSilenceReminderAndALeanPrompt(t *testing.T) {
	const force = false
	argv, env, err := newLaunchRig(t).build("ann", nil, force, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["QUIET_TURNS"] != "1" || !slices.Contains(argv, "--lean") {
		t.Fatalf("%v %v", argv, env["QUIET_TURNS"])
	}
}
