package daemon

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/runner"
)

// An accepted Update is an action of its machine that runs until the machine is heard on another version, then ends done; a machine whose
// app stopped updating, or that did not come back in time, ends it failed with why.
func TestAnAcceptedUpdateIsAnActionThatEndsWithTheMachinesVersionOrAReason(t *testing.T) {
	t.Parallel()
	d, own, _, app := clusterOf(t)
	update := updateFrom(t, founderOn(t, d))
	state := func(params string) {
		t.Helper()
		if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":`+params+`}`); r["result"] == nil {
			t.Fatalf("app.state %s: %v", params, r)
		}
	}
	node, err := d.nodeOfDevice(own)
	if err != nil {
		t.Fatal(err)
	}
	last := func() actions.Row {
		t.Helper()
		row, found, err := actions.LastOf(d.db, node, actions.KindUpdate)
		if err != nil || !found {
			t.Fatalf("no update action: %v %v", found, err)
		}
		return row
	}
	asked := func() {
		t.Helper()
		got := update(own)
		ask := app.read(t)
		app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, ask["id"]))
		if r := <-got; r["result"] == nil {
			t.Fatalf("the app installs: %v", r)
		}
	}
	state(`{"version":"0.42.1","ready":"0.43.0","channel":"stable"}`)

	// Heard on the new version: done, saying which.
	asked()
	if row := last(); row.State != actions.Running || row.Stage != "preparing" {
		t.Fatalf("while it runs: %+v", row)
	}
	if err := d.settleUpdates(time.Now()); err != nil || last().State != actions.Running {
		t.Fatalf("nothing moved yet: %v %+v", err, last())
	}
	state(`{"version":"0.43.0","ready":"0.44.0","channel":"stable"}`)
	d.nodes.Version = "0.43.0+2b3c4d5" // the daemon the new app carries
	if err := d.settleUpdates(time.Now()); err != nil {
		t.Fatal(err)
	}
	if row := last(); row.State != actions.Done || !strings.HasSuffix(row.Said, "updated to 0.43.0.") || row.EndedAt == 0 {
		t.Fatalf("heard on the new version: %+v", row)
	}

	// The app reports an update in progress and then none, on the same version: it stopped.
	asked()
	state(`{"version":"0.43.0","ready":"0.44.0","channel":"stable","update":{"phase":"downloading","fraction":0.5}}`)
	if err := d.settleUpdates(time.Now()); err != nil || last().State != actions.Running || last().Stage != "downloading" {
		t.Fatalf("downloading: %v %+v", err, last())
	}
	if p := last().Progress; p == nil || p.Done != 50 || p.Of != 100 {
		t.Fatalf("a download at half counts 50 of 100: %+v", last().Progress)
	}
	state(`{"version":"0.43.0","ready":"0.44.0","channel":"stable"}`)
	at := time.Now()
	if err := d.settleUpdates(at); err != nil || last().State != actions.Running {
		t.Fatalf("seen to stop, but it may still be heard on its new version: %v %+v", err, last())
	}
	if err := d.settleUpdates(at.Add(updateStoppedGrace + time.Second)); err != nil {
		t.Fatal(err)
	}
	if row := last(); row.State != actions.Failed || !strings.Contains(row.Said, "stopped updating and still runs") {
		t.Fatalf("the app stopped: %+v", row)
	}

	// A machine that never comes back on the new version: failed once the hold's time has passed, and the next Update begins a new one.
	first := last().ID
	asked()
	if last().ID == first || last().State != actions.Running {
		t.Fatalf("a new update did not begin: %+v", last())
	}
	d.updateRows.drop(last().ID) // as after a restart of the daemon: no hold of this process says it stopped
	if err := d.settleUpdates(time.Now().Add(updateHoldFor + time.Minute)); err != nil {
		t.Fatal(err)
	}
	if row := last(); row.State != actions.Failed || !strings.Contains(row.Said, "did not come back on the new version within 20 minutes") {
		t.Fatalf("it never came back: %+v", row)
	}
}

// A press hides how the person's other machines' earlier Updates failed, and one asked for it has an action of its own, which ends with
// its version as a pressed one's does.
func TestACarriedPressClearsTheOldFailureAndFollowsTheMachinesItAsks(t *testing.T) {
	t.Parallel()
	d, own, _, app := clusterOf(t)
	if _, err := d.db.Exec("UPDATE nodes SET person = 1 WHERE id = 'n-box'"); err != nil {
		t.Fatal(err)
	}
	var old []int64
	for range 2 {
		up, _, err := actions.Begin(d.db, actions.KindUpdate, "n-box", "", "preparing", nil, 10)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := actions.End(d.db, up.ID, actions.Failed, "box stopped updating.", 20); err != nil {
			t.Fatal(err)
		}
		old = append(old, up.ID)
	}
	if r := app.raw(t, `{"jsonrpc":"2.0","id":2,"method":"app.state","params":{"version":"0.42.1","ready":"0.43.0","channel":"stable"}}`); r["result"] == nil {
		t.Fatalf("app.state: %v", r)
	}
	got := updateFrom(t, founderOn(t, d))(own)
	app.send(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%q,"result":{}}`, app.read(t)["id"]))
	if r := <-got; r["result"] == nil {
		t.Fatalf("the press: %v", r)
	}
	for _, id := range old {
		if row, err := actions.Get(d.db, id); err != nil || row.DismissedAt == 0 {
			t.Fatalf("an earlier failure still shows: %v %+v", err, row)
		}
	}
	hear := func(v string) {
		d.nodes.Hear("n-box", runner.Beat{Version: v}, time.Now())
	}
	hear("v0")
	d.nodes.PressAsked("n-box")
	last := func() actions.Row {
		t.Helper()
		row, found, err := actions.LastOf(d.db, "n-box", actions.KindUpdate)
		if err != nil || !found {
			t.Fatalf("no update action: %v %v", found, err)
		}
		return row
	}
	if row := last(); row.State != actions.Running || !d.updates.holds("n-box") {
		t.Fatalf("while it runs: %+v", row)
	}
	hear("v1")
	if err := d.settleUpdates(time.Now()); err != nil {
		t.Fatal(err)
	}
	if row := last(); row.State != actions.Done {
		t.Fatalf("heard on the new version: %+v", row)
	}
}

// A press that asks a machine's daemon and app for the release is one action until both run it, whichever is there first.
func TestOnePressIsOneActionUntilTheDaemonAndTheAppBothRunTheRelease(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	d.nodes.Version = "0.43.0+2b3c4d5"
	hear := func(daemon, app string) {
		d.nodes.Hear("n-box", runner.Beat{Version: daemon, App: &runner.App{Version: app, Channel: "stable"}}, time.Now())
	}
	settle := func(want string) {
		t.Helper()
		if err := d.settleUpdates(time.Now()); err != nil {
			t.Fatal(err)
		}
		row, found, err := actions.LastOf(d.db, "n-box", actions.KindUpdate)
		if err != nil || !found || row.State != want {
			t.Fatalf("want %s: %v %v %+v", want, found, err, row)
		}
	}
	hear("0.42.1+1a2b3c4", "0.42.1")
	d.carriedUpdateAsked("n-box")
	hear("0.43.0+2b3c4d5", "0.42.1")
	settle(actions.Running)
	if got := d.nodeFacts("n-box").Updating; got == nil {
		t.Fatal("the daemon is there, the app is not: it no longer shows as updating")
	}
	d.carriedUpdateAsked("n-box")
	hear("0.43.0+2b3c4d5", "0.43.0")
	settle(actions.Done)
	var rows int
	if err := d.db.QueryRow("SELECT count(*) FROM actions WHERE kind = 'update' AND subject = 'n-box'").Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("one press, %d actions: %v", rows, err)
	}
}

// The main computer's restart on the new version loses its holds. It then says no update of itself, not an earlier step of one, and
// the person's next machine, asked once the new daemon hears it, starts at the first step and only goes forward.
func TestTheStepsOfAnUpdateKeepTheirOrderAcrossTheMainComputersRestart(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	hear := func(app string, report *runner.AppUpdating) {
		d.nodes.Hear("n-box", runner.Beat{Version: "0.42.1+1a2b3c4", App: &runner.App{Version: app, Channel: "stable", Update: report}}, time.Now())
	}
	says := func(node, want string) {
		t.Helper()
		got := ""
		if u := d.nodeFacts(node).Updating; u != nil {
			got = u.Phase
		}
		if got != want {
			t.Fatalf("%s: %q, want %q", node, got, want)
		}
	}
	self := d.nodes.Self
	d.carriedUpdateAsked(self)
	d.updates.appReported(self, "0.42.1", &runner.AppUpdating{Phase: "installing"})
	says(self, "restarting")

	d.Close()
	next, err := Start(d.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	d = next
	d.nodes.Version = "0.43.0+2b3c4d5"
	says(self, "")
	hear("0.42.1", nil)
	says("n-box", "")
	d.carriedUpdateAsked("n-box")
	says("n-box", "preparing")
	for _, step := range []struct {
		report *runner.AppUpdating
		want   string
	}{
		{&runner.AppUpdating{Phase: "downloading"}, "downloading"},
		{&runner.AppUpdating{Phase: "installing"}, "installing"},
		{&runner.AppUpdating{Phase: "restarting"}, "restarting"},
	} {
		hear("0.42.1", step.report)
		says("n-box", step.want)
	}
}

// A make-main that stays running on a master that is still the master ends failed once the handover had its time.
func TestAMakeMainTheMasterStillRunsEndsFailedOnceTheHandoverHadItsTime(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	row, _, err := actions.Begin(d.db, actions.KindMakeMain, "n-box", "", "taking over", nil, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := d.settleUpdates(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Running {
		t.Fatalf("ended at once: %+v", got)
	}
	if err := d.settleUpdates(time.Now().Add(makeMainWait + time.Second)); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Failed || !strings.Contains(got.Said, "did not take over as the main computer") {
		t.Fatalf("%+v", got)
	}
}

// The board a machine takes over as master carries the make-main the old master began: it ends done as this machine starts.
func TestTheMachineMadeTheMainComputerEndsTheMakeMainItsBoardCarries(t *testing.T) {
	t.Parallel()
	d, _, _, _ := clusterOf(t)
	row, _, err := actions.Begin(d.db, actions.KindMakeMain, d.nodes.Self, "", "taking over", nil, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := endMakeMain(d.db, d.nodes.Self, "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, _ := actions.Get(d.db, row.ID); got.State != actions.Done || !strings.HasSuffix(got.Said, " is the main computer now.") {
		t.Fatalf("%+v", got)
	}
}

// A pairing is an action of its code: running while the code waits for a device, failed with why when the device says it could not use
// it, done when one joins; and devices.list carries the last one, and each machine's last update on its device.
func TestAPairingIsAnActionThatEndsWithTheDevicesReason(t *testing.T) {
	t.Parallel()
	d, own, _, _ := clusterOf(t)
	c := founderOn(t, d)
	call := func(method, params string) map[string]any {
		t.Helper()
		r := c.raw(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":7,"method":%q,"params":%s}`, method, params))
		if r["result"] == nil {
			t.Fatalf("%s: %v", method, r)
		}
		return r["result"].(map[string]any)
	}
	last := func() map[string]any {
		t.Helper()
		got := call("devices.list", `{}`)["last_pairing"]
		m, _ := got.(map[string]any)
		return m
	}
	if last() != nil {
		t.Fatalf("a pairing before any: %v", last())
	}
	first := call("device.pair", `{"request_id":"p1"}`)
	if got := last(); got["state"] != "running" || got["kind"] != "pair" || got["stage"] != "waiting" {
		t.Fatalf("while the code waits: %v", got)
	}
	if r := c.raw(t, `{"jsonrpc":"2.0","id":8,"method":"device.redeem_failed","params":{"code":"NOPE-NOPE","reason":"x","request_id":"f0"}}`); r["error"] == nil {
		t.Fatalf("a code that is none: %v", r)
	}
	call("device.redeem_failed", fmt.Sprintf(`{"code":%q,"reason":"This app is too old to join.\nUpdate it.","request_id":"f1"}`, first["code"]))
	if got := last(); got["state"] != "failed" || got["said"] != "The device could not join: This app is too old to join. Update it." {
		t.Fatalf("the device refused: %v", got)
	}
	if r := c.raw(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":9,"method":"device.redeem","params":{"code":%q,"name":"Phone","request_id":"r1"}}`, first["code"])); r["error"] == nil {
		t.Fatalf("the code lives after the device gave it up: %v", r)
	}
	second := call("device.pair", `{"request_id":"p2"}`)
	call("device.redeem", fmt.Sprintf(`{"code":%q,"name":"Phone","request_id":"r2"}`, second["code"]))
	if got := last(); got["state"] != "done" || got["said"] != "Phone joined." {
		t.Fatalf("a device joined: %v", got)
	}
	// A code nobody used ends failed once it ran out.
	third := call("device.pair", `{"request_id":"p3","ttl_s":1}`)
	_ = third
	d.endOldPairings(time.Now().Add(time.Minute))
	if got := last(); got["state"] != "failed" || got["said"] != "No device used the code before it ran out." {
		t.Fatalf("the code ran out: %v", got)
	}
	// The machine's last update rides its device in devices.list.
	node, _ := d.nodeOfDevice(own)
	if _, _, err := actions.Begin(d.db, actions.KindUpdate, node, "", "preparing", nil, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	for _, row := range call("devices.list", `{}`)["devices"].([]any) {
		if row := row.(map[string]any); row["id"] == own {
			if la, _ := row["last_action"].(map[string]any); la["kind"] != "update" || la["state"] != "running" {
				t.Fatalf("its last action: %v", row["last_action"])
			}
			return
		}
	}
	t.Fatal("the machine's device is not listed")
}

func TestNodeStatusCarriesTheMachinesLastUpdateOrMakeMain(t *testing.T) {
	t.Parallel()
	d, own, _, _ := clusterOf(t)
	c := founderOn(t, d)
	node, _ := d.nodeOfDevice(own)
	lastOf := func() map[string]any {
		t.Helper()
		r := c.raw(t, `{"jsonrpc":"2.0","id":3,"method":"node.status","params":{}}`)
		for _, n := range r["result"].(map[string]any)["nodes"].([]any) {
			if n := n.(map[string]any); n["id"] == node {
				la, _ := n["last_action"].(map[string]any)
				return la
			}
		}
		t.Fatal("the machine is not listed")
		return nil
	}
	if lastOf() != nil {
		t.Fatalf("before any: %v", lastOf())
	}
	up, _, _ := actions.Begin(d.db, actions.KindUpdate, node, "", "preparing", nil, 10)
	_, _ = actions.End(d.db, up.ID, actions.Failed, "Mac stopped updating.", 20)
	if la := lastOf(); la["kind"] != "update" || la["state"] != "failed" || la["said"] != "Mac stopped updating." {
		t.Fatalf("an update: %v", la)
	}
	if _, _, err := actions.Begin(d.db, actions.KindMakeMain, node, "", "taking over", nil, 30); err != nil {
		t.Fatal(err)
	}
	if la := lastOf(); la["kind"] != "make_main" || la["state"] != "running" {
		t.Fatalf("the newer kind shows: %v", la)
	}
}
