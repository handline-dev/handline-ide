package paths

import (
	"os"
	"testing"
)

// A test binary started from an agent's shell inherits HANDLINE_HOME at the live home, and a test that sets none would open the live
// database (and migrate it under the running daemon), or hand that home to a process it starts. It is dropped before any test runs:
// a test gets a home only from its own Setenv or fixture, else the stand-in under UserHome. With no TEST_ROOT set, the stand-in is put
// in the environment too, so a daemon or hl a test starts never reaches the real user home either.
func init() {
	if testing.Testing() {
		dropLiveHome()
		for _, name := range toolFolderVars {
			os.Unsetenv(name)
		}
		if t, ok := Getenv("TEST_ROOT"); !ok || t == "" {
			os.Setenv("HANDLINE_TEST_ROOT", testRoot())
		}
	}
}

// toolFolderVars name the folder an agent CLI or gh keeps its login and config in. An agent's shell names its live ones, which a CLI
// stand-in a test runs would write to: a test binary drops them whatever they name (a test that needs one sets it), and
// tools/test-go.sh unsets them for the test binaries that do not link this package.
var toolFolderVars = []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "GH_CONFIG_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME",
	"OPENCODE_CONFIG", "OPENCODE_CONFIG_DIR"}

// dropLiveHome unsets HANDLINE_HOME when it names the live home.
func dropLiveHome() {
	if h, ok := Getenv("HOME"); ok && h != "" && IsLive(h) {
		os.Unsetenv("HANDLINE_HOME")
	}
}
