package daemon

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// An Update shows the machine as preparing from the moment it is asked until it is heard on another daemon or app version, it is refused
// with none accepted, or the bound passes; an app not heard (one quitting to install) is no new version, and the app's own report, when
// valid, is what shows meanwhile.
func TestAnUpdateHoldsTheMachineAsUpdatingUntilANewVersionIsHeard(t *testing.T) {
	var h updateHolds
	at := time.Unix(1000, 0)
	phase := func(daemon, app string, report *runner.AppUpdating, now time.Time) string {
		if u := h.updating("m", daemon, app, report, now); u != nil {
			return u.Phase
		}
		return ""
	}
	minute := at.Add(time.Minute)
	if got := phase("v1", "1.0", nil, at); got != "" {
		t.Fatalf("no Update: %q", got)
	}
	h.begin("m", "v1", "1.0", at)
	if got := phase("v1", "1.0", nil, at); got != "preparing" {
		t.Fatalf("asked: %q", got)
	}
	h.end("m", updateAccepted)
	if got := phase("v1", "", nil, minute); got != "preparing" {
		t.Fatalf("accepted, the app quit to install: %q", got)
	}
	half := 0.5
	if got := phase("v1", "1.0", &runner.AppUpdating{Phase: "downloading", Fraction: &half}, minute); got != "downloading" {
		t.Fatalf("the app's report: %q", got)
	}
	if got := phase("v1", "1.0", &runner.AppUpdating{Phase: "resting"}, minute); got != "preparing" {
		t.Fatalf("an unknown phase reported: %q", got)
	}
	if got := phase("v1", "1.1", nil, minute); got != "" {
		t.Fatalf("heard on a new app version: %q", got)
	}
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("the hold came back: %q", got)
	}
	h.begin("m", "v1", "1.0", at)
	h.end("m", updateAccepted)
	if got := phase("v2", "1.0", nil, minute); got != "" {
		t.Fatalf("heard on a new daemon version: %q", got)
	}
	h.begin("m", "v1", "1.0", at)
	h.end("m", updateAccepted)
	if got := phase("v1", "1.0", nil, at.Add(updateHoldFor-time.Second)); got != "preparing" {
		t.Fatalf("just inside the bound: %q", got)
	}
	if got := phase("v1", "1.0", nil, at.Add(updateHoldFor)); got != "" {
		t.Fatalf("the bound passed: %q", got)
	}
	h.begin("m", "v1", "1.0", at)
	h.end("m", updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("refused: %q", got)
	}
	h.begin("m", "v1", "1.0", at)
	h.end("m", updateAccepted)
	h.begin("m", "v1", "1.0", minute)
	h.end("m", updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "preparing" {
		t.Fatalf("a second Update refused after the first was accepted: %q", got)
	}
	h.updating("m", "v2", "1.0", nil, minute)
	h.begin("m", "v1", "1.0", at)
	h.begin("m", "v1", "1.0", at)
	h.end("m", updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "preparing" {
		t.Fatalf("one of two Updates refused, the other still asked: %q", got)
	}
	h.end("m", updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("both refused: %q", got)
	}
}

// An app's update report is taken as the contract has it: a known phase, a fraction from 0 to 1 as either number form, and no other key.
func TestAnAppsUpdateReportIsReadAsTheContractHasIt(t *testing.T) {
	for _, c := range []struct {
		v  any
		ok bool
	}{
		{map[string]any{"phase": "installing"}, true},
		{map[string]any{"phase": "downloading", "fraction": 0.5}, true},
		{map[string]any{"phase": "downloading", "fraction": json.Number("1")}, true},
		{map[string]any{"phase": "downloading", "fraction": json.Number("1e400")}, false},
		{map[string]any{"phase": "downloading", "fraction": "half"}, false},
		{map[string]any{"phase": "downloading", "fraction": -0.1}, false},
		{map[string]any{"phase": "resting"}, false},
		{map[string]any{"fraction": 0.5}, false},
		{map[string]any{"phase": "installing", "eta": 3}, false},
		{"installing", false},
	} {
		if _, ok := runner.UpdatingOf(c.v); ok != c.ok {
			t.Errorf("%v: ok %v, want %v", c.v, ok, c.ok)
		}
	}
}
