package lifecycle

import (
	"os"
	"reflect"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team/teamtest"
)

// choiceRig is ann on two claude accounts, a and b, and a codex one, c, with the accounts in walled at their limit until the time given.
func choiceRig(t *testing.T, pin string, walled map[string]int64) *launchRig {
	t.Helper()
	r := pinRig(t, pin)
	if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, "c"), 0o755); err != nil {
		t.Fatal(err)
	}
	r.l.Ports.Vendors = pinVendors{of: map[string]string{"a": "claude", "b": "claude", "c": "codex"}}
	full := 100
	by := map[string]AccountStatus{}
	for acct, reset := range walled {
		by[acct] = AccountStatus{Exists: true, ShortTrusted: &full, ShortReset: reset, ShortLabel: "5h"}
	}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", by: by}
	return r
}

func TestWhatAnAgentAtItsLimitCanDo(t *testing.T) {
	for _, c := range []struct {
		name, pin string
		walled    map[string]int64
		want      LimitChoices
	}{
		{"its own tool and another have room", "", map[string]int64{"a": 9000}, LimitChoices{Accounts: []string{"b"}, OtherTools: []string{"c"}}},
		{"only another tool has", "", map[string]int64{"a": 9000, "b": 7000},
			LimitChoices{OtherTools: []string{"c"}, First: &AccountReset{Account: "b", Until: 7000}}},
		{"nothing has", "", map[string]int64{"a": 9000, "b": 0, "c": 7000}, LimitChoices{First: &AccountReset{Account: "a", Until: 9000}}},
		{"pinned", "a", map[string]int64{"a": 9000}, LimitChoices{}},
	} {
		r := choiceRig(t, c.pin, c.walled)
		if got := r.l.LimitChoices("ann", map[string]string{"a": "waited on"}, switchable); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestTheAccountsOfOtherToolsAreGroupedByTool(t *testing.T) {
	for _, c := range []struct {
		name, d, e string // the tools of the accounts d and e, beside c on codex
		head       map[string]float64
		want       []string
	}{
		{"two of one tool", "codex", "claude", map[string]float64{"c": 10, "d": 40}, []string{"d", "c"}},
		{"two other tools", "opencode", "codex", map[string]float64{"c": 10, "d": 40, "e": 70}, []string{"e", "c", "d"}},
	} {
		r := choiceRig(t, "", map[string]int64{"a": 9000})
		for _, a := range []string{"d", "e"} {
			if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, a), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		r.l.Ports.Vendors = pinVendors{of: map[string]string{"a": "claude", "b": "claude", "c": "codex", "d": c.d, "e": c.e}}
		u := r.l.Ports.Usage.(fakeUsage)
		u.head = c.head
		r.l.Ports.Usage = u
		if got := r.l.LimitChoices("ann", map[string]string{"a": "waited on"}, switchable); !reflect.DeepEqual(got.OtherTools, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got.OtherTools, c.want)
		}
	}
}

func TestAPausedAccountIsNotAtItsLimit(t *testing.T) {
	r := choiceRig(t, "", map[string]int64{"a": 9000})
	u := r.l.Ports.Usage.(fakeUsage)
	u.by["b"] = AccountStatus{Exists: true, Paused: true}
	if got := r.l.LimitChoices("ann", nil, noSwitch); got.First != nil {
		t.Fatalf("%+v", got.First)
	}
}

// An account with both windows full is free at the later one, so another that is free before that lifts first.
func TestTheFirstToBeFreeIsRankedByItsLastFullWindow(t *testing.T) {
	r := choiceRig(t, "", map[string]int64{"a": 100, "b": 200})
	u := r.l.Ports.Usage.(fakeUsage)
	r.l.Ports.Usage = longWalls{u, map[string]int64{"a": 900}}
	if w := r.l.FreesFirst("ann"); w == nil || w.Account != "b" {
		t.Fatalf("%+v", w)
	}
}

// longWalls is fakeUsage with a second, later full window on some accounts.
type longWalls struct {
	fakeUsage
	long map[string]int64
}

func (u longWalls) Wall(acct, agent string) *usage.Wall {
	w := u.fakeUsage.Wall(acct, agent)
	if w != nil && u.long[acct] != 0 {
		w.Longer = &usage.Wall{Pct: 100, Label: "7d", Reset: u.long[acct], Long: true}
	}
	return w
}
