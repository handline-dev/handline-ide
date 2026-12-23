package lifecycle

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/livetest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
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
	for _, q := range []struct {
		text sqltext.SQL
		args []any
	}{
		{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)", nil},
		{"UPDATE accounts SET owner = 'p2' WHERE name = ?", []any{theirs}},
		{"UPDATE agents SET owner = 'p2' WHERE 'a' || id = ?", []any{lab}},
	} {
		if _, err := r.l.Q.Exec(string(q.text), q.args...); err != nil {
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

// TestLivePeoplesSeatsOfOneAgentRunOnTheirOwnAccounts: one agent of the owner's and a member's seat of it, an account each person added;
// the agent is placed on the owner's account and the seat on the member's, and a turn of each there answers. Accounts as above.
// HANDLINE_LIVE=1 HANDLINE_LIVE_ACCOUNT=<a> HANDLINE_LIVE_ACCOUNT_2=<b> go test -run TestLivePeoplesSeatsOfOneAgentRunOnTheirOwnAccounts -v ./scheduler/lifecycle
func TestLivePeoplesSeatsOfOneAgentRunOnTheirOwnAccounts(t *testing.T) {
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
	teamtest.Seed(t, r.l.Home, "shop")
	addAccounts(t, r, mine, theirs)
	shop := teamtest.Key(t, r.l.Home, "shop")
	for _, q := range []struct {
		text sqltext.SQL
		args []any
	}{
		{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)", nil},
		{"UPDATE accounts SET owner = 'p2' WHERE name = ?", []any{theirs}},
	} {
		if _, err := r.l.Q.Exec(string(q.text), q.args...); err != nil {
			t.Fatal(err)
		}
	}
	kims, err := team.SeatFor(r.l.Q, shop, "p2", 1)
	if err != nil || kims == shop {
		t.Fatalf("Kim's seat of shop: %q %v", kims, err)
	}
	for _, c := range []struct{ seat, person, want string }{{shop, "p1", mine}, {kims, "p2", theirs}} {
		got := r.l.placed(c.seat)
		if got != c.want {
			t.Fatalf("%s (for %s) placed on %q, want %s", c.seat, c.person, got, c.want)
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
			t.Fatalf("a turn of %s on %s: %v", c.seat, got, err)
		}
		t.Logf("shop's seat %s for %s runs on %s and answers %q", c.seat, c.person, got, strings.TrimSpace(string(out)))
	}
}
