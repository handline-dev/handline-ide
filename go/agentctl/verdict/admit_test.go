package verdict

import (
	"reflect"
	"testing"
)

func TestAdmitGivesEachTierAndEveryReasonAgainstTheAccount(t *testing.T) {
	for _, c := range []struct {
		name string
		in   Account
		want Admission
	}{
		{"being removed refuses before anything else", Account{Removing: true, NotFor: "busy", Assignable: true},
			Admission{Reasons: []string{"being removed"}}},
		{"another vendor's", Account{NotFor: "an opencode account", Assignable: true, NoReading: true},
			Admission{Reasons: []string{"an opencode account"}}},
		{"a fresh reading is the best and fits", Account{Assignable: true},
			Admission{Best: true, Fits: true}},
		{"never run: the first fallback, and nothing known is against it", Account{AssignWhy: "no status.json", NoReading: true},
			Admission{NeverRun: true, Fits: true, Reasons: []string{"no reading yet - a session has never run on it"}}},
		{"a stale reading is not ranked, but it still fits", Account{AssignWhy: "the snapshot is stale (fail-closed)"},
			Admission{Fits: true, Reasons: []string{"the snapshot is stale (fail-closed)"}}},
		{"at the wall: neither tier, one reason when both say it",
			Account{AssignWhy: "5h usage at the wall (97%)", Wall: "5h usage at the wall (97%)"},
			Admission{Reasons: []string{"5h usage at the wall (97%)"}}},
	} {
		if got := Admit(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.name, got, c.want)
		}
	}
	if !(Account{NotFor: "x"}).Outright() || (Account{AssignWhy: "stale"}).Outright() {
		t.Error("Outright is removing or another vendor's, nothing about a reading")
	}
}
