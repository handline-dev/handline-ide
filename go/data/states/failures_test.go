package states

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/store"
)

func TestTheStreakStallsAtItsOneThresholdAndSaysWhy(t *testing.T) {
	d, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for i := int64(1); i < MaxFailures; i++ {
		if n, stalled, err := Fail(d, "a", verdict.StuckWake, "wakes failed", "no session"); err != nil || stalled || n != i {
			t.Fatalf("failure %d: %d %v %v", i, n, stalled, err)
		}
	}
	n, stalled, err := Fail(d, "a", verdict.StuckWake, "wakes failed", "no session")
	row, _ := db.GetAgentState(d, "a")
	if err != nil || !stalled || n != MaxFailures || row.State != Stalled || row.StallKind.String != string(verdict.StuckWake) ||
		row.Detail.String != "3 wakes failed: no session" || row.StallFacts()["why"] != "no session" {
		t.Fatalf("%d %v %v %+v", n, stalled, err, row)
	}
	if err := db.SetStalled(d, "a", string(verdict.StuckTrust), "folder-trust prompt", nil); err != nil {
		t.Fatal(err)
	}
	if _, stalled, err := Fail(d, "a", "", "failures", "again"); err != nil || stalled {
		t.Fatalf("a stall already raised was written over: %v %v", stalled, err)
	}
	if row, _ := db.GetAgentState(d, "a"); row.StallKind.String != string(verdict.StuckTrust) {
		t.Fatalf("%+v", row)
	}
	if err := db.ResetFailures(d, "a"); err != nil {
		t.Fatal(err)
	}
	if n, stalled, err := StallIfDue(d, "a", "", "failures", ""); err != nil || stalled || n != 0 {
		t.Fatalf("after the reset: %d %v %v", n, stalled, err)
	}
	if n, stalled, err := StallIfDue(d, "nobody", "", "failures", ""); err != nil || stalled || n != 0 {
		t.Fatalf("no row: %d %v %v", n, stalled, err)
	}
}
