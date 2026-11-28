package lifecycle

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// The launch asks the vendor for no reminder after quiet turns only when the setting says so: every agent's, and an agent's own over it.
func TestTheLaunchAsksForNoSilenceReminderWhenTheSettingSaysSo(t *testing.T) {
	launchFollowsTheSwitch(t, "no_silence_reminder", func(_ []string, env map[string]string) bool { return env["QUIET_TURNS"] == "1" })
}

// The launch asks the vendor for a lean prompt only when the setting says so: every agent's, and an agent's own over it.
func TestTheLaunchAsksForALeanPromptWhenTheSettingSaysSo(t *testing.T) {
	launchFollowsTheSwitch(t, "lean_prompt", func(argv []string, _ map[string]string) bool { return slices.Contains(argv, "--lean") })
}

// launchFollowsTheSwitch checks that ann's launch has what asked reads only while key is on: off by default, every agent's switch,
// and ann's own over it either way.
func launchFollowsTheSwitch(t *testing.T, key string, asked func(argv []string, env map[string]string) bool) {
	t.Helper()
	r := newLaunchRig(t)
	on := func() bool {
		t.Helper()
		argv, env, err := r.build("ann", nil, false, "main")
		if err != nil {
			t.Fatal(err)
		}
		return asked(argv, env)
	}
	global := func(v string) {
		t.Helper()
		path := paths.ConfigFile(r.l.Home)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(key+": "+v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if on() {
		t.Fatal("off by default")
	}
	global("true")
	if !on() {
		t.Fatal("every agent's switch is on")
	}
	teamtest.Set(t, r.l.Home, "ann", key, false)
	if on() {
		t.Fatal("the agent's own off is over every agent's on")
	}
	global("false")
	teamtest.Set(t, r.l.Home, "ann", key, true)
	if !on() {
		t.Fatal("the agent's own on is over every agent's off")
	}
}
