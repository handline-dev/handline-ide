package nodes

import (
	"slices"
	"testing"
	"time"

	_ "github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

// Each board account is read by one machine: the master for one logged in on it, else the machine up that joined first with it logged
// in, in its first folder. A refused login is still read where it is refused; a machine gone down gives its accounts to the next.
func TestEachAccountIsReadByOneMachine(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	storetest.Exec(t, r.DB, "INSERT INTO nodes(id, joined_at, working) VALUES('n2', 2, 1)")
	r.Polled = func(acct string) bool { return acct == "main" }
	ok := func(name string) runner.BeatAccount { return runner.BeatAccount{Name: name, Email: name + "@example.com"} }
	refused := func(name string) runner.BeatAccount {
		return runner.BeatAccount{Name: name, Email: name + "@example.com", LoginFailed: true}
	}
	r.links["n1"] = nil
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Accounts: []runner.BeatAccount{ok("a"), refused("b")}},
		accounts: map[string]string{"a": "alpha", "b": "beta"}}
	two := runner.Beat{Accounts: []runner.BeatAccount{ok("m"), ok("a1"), ok("a2"), ok("b"), ok("c"), ok("c2"), ok("x")}}
	boards := map[string]string{"m": "main", "a1": "alpha", "a2": "alpha", "b": "beta", "c": "gamma", "c2": "gamma"}
	if got := r.meterFolders("n2", two, boards); !slices.Equal(got, []string{"b", "c"}) {
		t.Fatalf("n2 reads %v, want beta (refused on n1) and gamma in its first folder", got)
	}
	if got := r.meterFolders("n1", r.beats["n1"].beat, r.beats["n1"].accounts); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("n1 reads %v, want alpha, which it joined first with, and its refused beta", got)
	}
	r.beats["n1"] = heard{at: now.Add(-2 * OfflineAfter), beat: r.beats["n1"].beat, accounts: r.beats["n1"].accounts}
	if got := r.meterFolders("n2", two, boards); !slices.Equal(got, []string{"a1", "b", "c"}) {
		t.Fatalf("with n1 down n2 reads %v", got)
	}
}

// A Codex account is read on every machine it is logged in on, the master's own reading or not: each has only its own turns' figures.
func TestACodexAccountIsReadByEveryMachine(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Polled = func(string) bool { return true }
	b := runner.Beat{Accounts: []runner.BeatAccount{{Name: "cx-1", Vendor: "codex"}, {Name: "c", Email: "c@example.com"}, {Name: "cx", Vendor: "codex"}}}
	r.links["n1"] = nil
	r.beats["n1"] = heard{at: now, beat: b, accounts: map[string]string{"cx-1": "cx", "c": "claude"}}
	for _, node := range []string{"n1", "n2"} {
		if got := r.meterFolders(node, b, r.beats["n1"].accounts); !slices.Equal(got, []string{"cx-1"}) {
			t.Errorf("%s reads %v, want the Codex account's folder alone", node, got)
		}
	}
}
