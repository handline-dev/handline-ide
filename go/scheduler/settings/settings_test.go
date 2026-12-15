package settings

import (
	"os"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// settingsWith is a home with config.yaml holding config and, given any, agent ann with these settings as key, value pairs.
func settingsWith(t *testing.T, config string, ann ...any) *Settings {
	t.Helper()
	home := t.TempDir()
	s := &Settings{Home: home}
	if config != "" {
		if err := os.WriteFile(paths.ConfigFile(home), []byte(config), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if len(ann) > 0 {
		teamtest.Set(t, home, "ann", ann...)
	}
	s.Roster = team.NewRoster(home) // after the seed: a roster of a home with no database yet has none
	return s
}

func TestSettingsReadTheAgentsOwnThenTheGlobalThenTheDefault(t *testing.T) {
	const on, off = true, false
	s := settingsWith(t, "compact_at_task_end: true\n", "compact_at_task_end", off)
	if s.AgentFlag("ann", CompactAtTaskEndKey, on) || !s.AgentFlag("bob", CompactAtTaskEndKey, off) || !s.Flag("absent", on) {
		t.Fatal("a switch: the agent's own, then config.yaml's, then the default")
	}
	// A config nobody can read is empty, not a failure.
	if bad := settingsWith(t, "{{{"); bad.Flag(CompactAtTaskEndKey, off) {
		t.Fatal("unreadable config")
	}
}
