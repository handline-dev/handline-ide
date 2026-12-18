package compose

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/sessionrpc"
)

// What a launch could not make or read reaches the daemon's log with the agent's name, once for each agent and reason however often the
// launch is tried.
func TestALaunchsWarningReachesTheLogOncePerAgentAndReason(t *testing.T) {
	p, _, env, _ := wiredWith(t, newFakeTerminals())
	if err := os.WriteFile(filepath.Join(p.home, "caches"), nil, 0o600); err != nil { // no agent's cache folder can be made
		t.Fatal(err)
	}
	var logs []string
	cfg := cfgOf(p)
	cfg.Log = func(format string, a ...any) { logs = append(logs, strings.TrimSpace(fmt.Sprintf(format, a...))) }
	lc := p.Lifecycle(cfg, LifecycleConfig{Env: env})
	for _, name := range []string{"alice", "alice", "bob"} {
		teamtest.Set(t, p.home, name, "sandbox", 1)
		if _, err := lc.prepareLaunch(sessionrpc.LaunchRequest{Agent: teamtest.Key(t, p.home, name), Cwd: t.TempDir(), Env: map[string]string{}, Binary: cfg.CLI, HlExe: cfg.CLI}); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	logs = slices.DeleteFunc(logs, func(l string) bool { return !strings.Contains(l, "cache folder") })
	if len(logs) != 2 || !strings.HasPrefix(logs[0], "launch of alice/lead: cannot make its cache folder") || !strings.HasPrefix(logs[1], "launch of bob/lead: cannot") {
		t.Fatalf("%q", logs)
	}
}
