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
	t.Parallel()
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
	hold := h.begin("m", "v1", "1.0", "", at)
	if got := phase("v1", "1.0", nil, at); got != "preparing" {
		t.Fatalf("asked: %q", got)
	}
	h.end("m", hold, updateAccepted)
	if got := phase("v1", "", nil, minute); got != "preparing" {
		t.Fatalf("accepted, the app quit to install: %q", got)
	}
	half := 0.5
	if got := phase("v1", "1.0", &runner.AppUpdating{Phase: "downloading", Fraction: &half}, minute); got != "downloading" {
		t.Fatalf("the app's report: %q", got)
	}
	if got := phase("v1", "1.0", &runner.AppUpdating{Phase: "resting"}, minute); got != "downloading" {
		t.Fatalf("an unknown phase reported: %q", got)
	}
	if got := phase("v1", "1.1", nil, minute); got != "" {
		t.Fatalf("heard on a new app version: %q", got)
	}
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("the hold came back: %q", got)
	}
	hold = h.begin("m", "v1", "1.0", "", at)
	h.end("m", hold, updateAccepted)
	if got := phase("v2", "1.0", nil, minute); got != "" {
		t.Fatalf("heard on a new daemon version: %q", got)
	}
	hold = h.begin("m", "v1", "1.0", "", at)
	h.end("m", hold, updateAccepted)
	if got := phase("v1", "1.0", nil, at.Add(updateHoldFor-time.Second)); got != "preparing" {
		t.Fatalf("just inside the bound: %q", got)
	}
	if got := phase("v1", "1.0", nil, at.Add(updateHoldFor)); got != "" {
		t.Fatalf("the bound passed: %q", got)
	}
	hold = h.begin("m", "v1", "1.0", "", at)
	h.end("m", hold, updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("refused: %q", got)
	}
	hold = h.begin("m", "v1", "1.0", "", at)
	h.end("m", hold, updateAccepted)
	hold = h.begin("m", "v1", "1.0", "", minute)
	h.end("m", hold, updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "preparing" {
		t.Fatalf("a second Update refused after the first was accepted: %q", got)
	}
	h.updating("m", "v2", "1.0", nil, minute)
	first := h.begin("m", "v1", "1.0", "", at)
	hold = h.begin("m", "v1", "1.0", "", at)
	h.end("m", first, updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "preparing" {
		t.Fatalf("one of two Updates refused, the other still asked: %q", got)
	}
	h.end("m", hold, updateRefused)
	if got := phase("v1", "1.0", nil, minute); got != "" {
		t.Fatalf("both refused: %q", got)
	}
}

func TestAnUpdateHoldEndsWhenTheAppReportsItStopped(t *testing.T) {
	t.Parallel()
	var holds updateHolds
	now := time.Unix(1000, 0)
	hold := holds.begin("mac", "v1", "1.0", "", now)
	holds.appReported("mac", "1.0", nil)
	if got := holds.updating("mac", "v1", "1.0", nil, now); got == nil || got.Phase != "preparing" {
		t.Fatalf("the app has yet to start: %v", got)
	}
	holds.appReported("mac", "1.0", &runner.AppUpdating{Phase: "downloading"})
	holds.appReported("mac", "", nil)
	if got := holds.updating("mac", "v1", "", nil, now); got == nil || got.Phase != "downloading" {
		t.Fatalf("the app went quiet: %v", got)
	}
	holds.appReported("mac", "1.0", nil)
	if got := holds.updating("mac", "v1", "1.0", nil, now); got != nil {
		t.Fatalf("the app stopped updating on the same version: %v", got)
	}

	retry := holds.begin("mac", "v1", "1.0", "", now)
	holds.end("mac", hold, updateAccepted)
	holds.end("mac", retry, updateRefused)
	if got := holds.updating("mac", "v1", "1.0", nil, now); got != nil {
		t.Fatalf("the previous reply kept the refused retry held: %v", got)
	}
}

func TestAppReportsClearUpdateHoldsWithoutAStatusRead(t *testing.T) {
	t.Parallel()
	daemon, _, _, app := clusterOf(t)
	now := time.Now()
	self := daemon.nodes.Self
	own := daemon.updates.begin(self, daemon.nodes.Version, "1.0", "", now)
	remote := daemon.updates.begin("n-box", "v1", "1.0", "", now)
	daemon.updates.end(self, own, updateAccepted)
	daemon.updates.end("n-box", remote, updateAccepted)
	daemon.nodes.Hear("n-box", runner.Beat{Version: "v1", App: &runner.App{
		Version: "1.0", Channel: "stable", Update: &runner.AppUpdating{Phase: "downloading"},
	}}, now)
	daemon.nodes.Hear("n-box", runner.Beat{Version: "v1", App: &runner.App{Version: "1.0"}}, now)
	if got := daemon.nodeFacts("n-box").Updating; got == nil || got.Phase != "downloading" {
		t.Fatalf("the runner's app quit: %v", got)
	}
	daemon.nodes.Hear("n-box", runner.Beat{Version: "v1", App: &runner.App{Version: "1.0", Channel: "stable"}}, now)
	for _, params := range []string{`{"version":"1.0","update":{"phase":"downloading"}}`, `{"version":"1.0"}`} {
		reply := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":`+params+`}`)
		if reply["result"] == nil {
			t.Fatalf("app.state: %v", reply)
		}
	}
	for _, node := range []string{self, "n-box"} {
		if facts := daemon.nodeFacts(node); !facts.Online || facts.App == nil || facts.Updating != nil {
			t.Fatalf("%s after the app stopped updating: %+v", node, facts)
		}
	}
}

// The phases of one press only go forward, a report nobody read in node.status counted too, and an app silent after installing is
// restarting.
func TestAnUpdateHoldsPhaseNeverGoesBack(t *testing.T) {
	t.Parallel()
	var holds updateHolds
	now := time.Unix(1000, 0)
	holds.begin("mac", "v1", "1.0", "", now)
	says := func(app string, report *runner.AppUpdating, want string) {
		t.Helper()
		if got := holds.updating("mac", "v1", app, report, now); got == nil || got.Phase != want {
			t.Fatalf("after %+v: %+v, want %s", report, got, want)
		}
	}
	says("1.0", nil, "preparing")
	holds.appReported("mac", "1.0", &runner.AppUpdating{Phase: "installing"})
	says("", nil, "restarting")
	for _, report := range []*runner.AppUpdating{{Phase: "installing"}, {Phase: "downloading"}, {Phase: "preparing"}, nil} {
		says("1.0", report, "restarting")
	}
	if got := holds.updating("mac", "v1", "", nil, now); got.Fraction == nil || *got.Fraction != 1 {
		t.Fatalf("restarting is past the download: %+v", got)
	}
}

// A hold that awaits a release lasts until daemon and app both run it, and says no share behind one it said before.
func TestAnUpdateHoldAwaitsBothOnTheReleaseAndItsShareNeverGoesDown(t *testing.T) {
	t.Parallel()
	var holds updateHolds
	now := time.Unix(1000, 0)
	holds.begin("mac", "1.0.0+a", "1.0.0", "1.1.0", now)
	share := func(daemon, app string, report *runner.AppUpdating) float64 {
		t.Helper()
		got := holds.updating("mac", daemon, app, report, now)
		if got == nil || got.Fraction == nil {
			t.Fatalf("on %s and %s: %+v", daemon, app, got)
		}
		return *got.Fraction
	}
	half, low := 0.5, 0.1
	share("1.0.0+a", "1.0.0", &runner.AppUpdating{Phase: "downloading", Fraction: &half})
	for _, report := range []*runner.AppUpdating{nil, {Phase: "installing"}, {Phase: "downloading", Fraction: &low}} {
		if got := share("1.1.0+b", "1.0.0", report); got != half {
			t.Fatalf("after %v at half: %v", report, got)
		}
	}
	share("1.0.0+a", "1.1.0", nil) // the app first: the daemon is still to come
	// Asked again while either half is still to come, the app there or quit to install, and no app to ask: the hold keeps waiting.
	for _, on := range []struct{ daemon, app string }{{"1.0.0+a", "1.1.0"}, {"1.1.0+b", ""}} {
		holds.begin("mac", on.daemon, on.app, "", now)
		share(on.daemon, on.app, nil)
	}
	if got := holds.updating("mac", "1.1.0+b", "1.1.0", nil, now); got != nil {
		t.Fatalf("both run it: %+v", got)
	}
}

// An app's update report is taken as the contract has it: a known phase, a fraction from 0 to 1 as either number form, and no other key.
func TestAnAppsUpdateReportIsReadAsTheContractHasIt(t *testing.T) {
	t.Parallel()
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
