package usage

import (
	"os"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

// Under the pace policy a subagent is refused only while its agent's account is over its pace, and a defined type starts even then; under
// fast nothing is refused. Every start that goes is recorded.
func TestTheUsagePolicyRefusesASubagentOnlyOverPaceAndNeverADefinedType(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	cfg := Config{}
	e := testEnv(home, clock)
	e.Config = func() Config { return cfg }
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	setAgent(t, q, "x", "RUNNING", "a")
	started := 0
	// Half the week gone, the line at 49: 40 is behind, 55 ahead, 70 over.
	for _, c := range []struct {
		name    string
		used    int
		policy  string
		defined bool
		refused bool
	}{
		{"behind", 40, "", false, false},
		{"ahead", 55, PolicyPace, false, false},
		{"over", 70, "", false, true},
		{"over, a defined type", 70, PolicyPace, true, false},
		{"over, fast", 70, PolicyFast, false, false},
		{"unknown pace", -1, PolicyPace, false, false},
	} {
		if c.used < 0 {
			writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{}})
		} else {
			weekAt(t, home, "a", c.used)
		}
		cfg = Config{}
		if c.policy != "" {
			cfg[PolicyKey] = c.policy
		}
		why, err := e.StartSubagent(q, "x", "s", clock, db.SubagentMeta{Type: "general-purpose"}, c.defined)
		if err != nil {
			t.Fatal(err)
		}
		if (why != "") != c.refused || (c.refused && why != OverPaceRefusal) {
			t.Errorf("%s: %q, refused want %v", c.name, why, c.refused)
		}
		if !c.refused {
			started++
		}
	}
	var n int
	if err := q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = ?", db.SubagentStart).Scan(&n); err != nil || n != started {
		t.Fatalf("%d starts recorded, want %d (%v)", n, started, err)
	}
}

// A seat is held only while every account it may run on is over its pace under the pace policy.
func TestOverPaceHoldsOnlyWhenEveryAccountIsOverUnderThePacePolicy(t *testing.T) {
	home := t.TempDir()
	cfg := Config{}
	e := testEnv(home, clock)
	e.Config = func() Config { return cfg }
	weekAt(t, home, "a", 70)
	weekAt(t, home, "b", 40)
	if why := e.OverPace([]string{"a", "b"}); why != "" {
		t.Errorf("one account on pace: %q", why)
	}
	if why := e.OverPace([]string{"a"}); why == "" {
		t.Error("its only account over: nothing held")
	}
	weekAt(t, home, "b", 80)
	if why := e.OverPace([]string{"a", "b"}); why == "" {
		t.Error("every account over: nothing held")
	}
	if why := e.OverPace([]string{"a", "b", "c"}); why != "" {
		t.Errorf("an account of unknown pace: %q", why)
	}
	if why := e.OverPace(nil); why != "" {
		t.Errorf("no account: %q", why)
	}
	cfg[PolicyKey] = PolicyFast
	if why := e.OverPace([]string{"a", "b"}); why != "" {
		t.Errorf("fast: %q", why)
	}
}

func TestTheUsagePolicyIsPaceUnlessSetToFast(t *testing.T) {
	for v, want := range map[any]string{nil: PolicyPace, "pace": PolicyPace, "fast": PolicyFast, "slow": PolicyPace, true: PolicyPace} {
		if got := PolicyOf(Config{PolicyKey: v}); got != want {
			t.Errorf("%v: %s, want %s", v, got, want)
		}
	}
}
