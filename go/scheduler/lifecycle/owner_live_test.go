package lifecycle

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/livetest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// TestLiveEachAgentRunsOnItsOwnersAccount: two people, an account and an agent each; each agent is placed on its owner's account and
// a turn of it there answers. HANDLINE_LIVE_ACCOUNT names the owner's account, HANDLINE_LIVE_ACCOUNT_2 the member's.
// HANDLINE_LIVE=1 HANDLINE_LIVE_ACCOUNT=<a> HANDLINE_LIVE_ACCOUNT_2=<b> go test -run TestLiveEachAgentRunsOnItsOwnersAccount -v ./scheduler/lifecycle
func TestLiveEachAgentRunsOnItsOwnersAccount(t *testing.T) {
	mine := livetest.Pick(t).Name
	theirs := os.Getenv("HANDLINE_LIVE_ACCOUNT_2")
	if theirs == "" || theirs == mine {
		t.Fatal("HANDLINE_LIVE_ACCOUNT_2 names a second account, the member's")
	}
	path, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	r := newLaunchRig(t)
	teamtest.Seed(t, r.l.Home, "shop", "lab")
	addAccounts(t, r, mine, theirs)
	shop, lab := teamtest.Key(t, r.l.Home, "shop"), teamtest.Key(t, r.l.Home, "lab")
	for _, q := range []string{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE accounts SET owner = 'p2' WHERE name = '" + theirs + "'",
		"UPDATE agents SET owner = 'p2' WHERE 'a' || id = '" + lab + "'"} {
		if _, err := r.l.Q.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for agent, want := range map[string]string{shop: mine, lab: theirs} {
		got := r.l.placed(agent)
		if got != want {
			t.Fatalf("%s placed on %q, want its owner's %s", agent, got, want)
		}
		dir, err := team.AccountConfigDir(r.l.Home, got)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(path, "-p", "--model", "haiku", "Reply with only: OK")
		cmd.Dir = t.TempDir()
		cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+dir)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("a turn of %s on %s: %v", agent, got, err)
		}
		t.Logf("%s (owner %s) runs on %s and answers %q", agent, map[string]string{shop: "p1", lab: "p2"}[agent], got, strings.TrimSpace(string(out)))
	}
}
