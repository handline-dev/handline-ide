package nodes

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// noWait asks for an Update without waiting for a beat to take it.
const noWait = false

// buildOf is a Build of two small files standing in for handlined and hl.
func buildOf(t *testing.T) *Build {
	t.Helper()
	dir := t.TempDir()
	for _, n := range runner.BuildNames {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("the "+n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b, err := OpenBuild(filepath.Join(dir, "handlined"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b
}

// A runner of the master's platform on another version is offered the master's build if it is the owner's, another person's only
// once its Update was asked, and then to take at once; another platform never, and keeps "update it to take work".
func TestTheMastersBuildIsOfferedToTheOwnersMachineOrOnUpdate(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 1 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.Build = buildOf(t)
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform()}}
	r.links["n1"] = nil
	o := r.offer("n1", r.beats["n1"].beat)
	if o == nil || o.Version != "v1" || o.Now || len(o.Files) != 2 || o.Files[0].Name != "handlined" || o.Files[0].Size != int64(len("the handlined")) {
		t.Fatalf("the owner's: %+v", o)
	}
	if why := r.Takes("n1"); !strings.HasSuffix(why.Cause, "too old for this main computer: it starts again on the main computer's build once no agent turn runs there") {
		t.Fatalf("the owner's, taking it: %q", why)
	}
	held := false
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.0", May: &held}}}
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "update it to take work") {
		t.Fatalf("the owner's, its app holding updates: %q", why)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform()}}
	r.DB.Exec("UPDATE nodes SET person = 2 WHERE id = 'n1'")
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("another person's machine: %+v", o)
	}
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "update it to take work") {
		t.Fatalf("another person's machine: %q", why)
	}
	if _, err := r.ask("n1", noWait); err != nil {
		t.Fatal(err)
	}
	if o := r.offer("n1", r.beats["n1"].beat); o == nil || !o.Now {
		t.Fatalf("another person's, Update asked: %+v", o)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: "plan9/mips"}}
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("another platform: %+v", o)
	}
	if _, err := r.ask("n1", noWait); err == nil || !strings.Contains(err.Error(), "install Handline there") {
		t.Fatalf("Update on another platform: %v", err)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform(), BuildRefused: "its sha256 is x"}}
	if why := r.Takes("n1"); !strings.Contains(why.Cause, "refused the main computer's build: its sha256 is x") {
		t.Fatalf("refused: %q", why)
	}
}

// A lent Mac's app is told the master's release, never its own channel's newest, and follows when the master moves: at once once its
// Update was asked, else by itself; the ask ends once it runs it.
func TestALentMacsAppInstallsTheMastersReleaseAndFollowsIt(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.Version, r.Build = "0.1.16+1a2b3c4", buildOf(t)
	appUpdate := func(b runner.Beat) *runner.AppUpdate {
		u, _ := r.appUpdate("n1", b)
		return u
	}
	beat := runner.Beat{Version: r.Version, Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Ready: "0.1.18", Channel: "canary"}}
	r.beats["n1"] = heard{at: now, beat: beat}
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: runner.InstallIdle}) {
		t.Fatalf("another person's Mac, not asked: %+v", u)
	}
	if got := r.UpdateTo(beat); got != "0.1.16" {
		t.Fatalf("its Update installs %q, not the master's release", got)
	}
	if _, err := r.ask("n1", noWait); err != nil {
		t.Fatalf("Update of an app behind the master, on the master's build: %v", err)
	}
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: "now"}) {
		t.Fatalf("asked: %+v", u)
	}
	if u := appUpdate(beat); u == nil || u.Install != "now" {
		t.Fatalf("an ask is kept until the app runs the release: %+v", u)
	}
	if _, handed := r.appUpdate("n1", runner.Beat{}); handed || r.appAsks["n1"] != "" {
		t.Fatal("an ask outlived a beat with no app")
	}
	if _, err := r.ask("n1", noWait); err != nil {
		t.Fatal(err)
	}
	if r.updates["n1"] {
		t.Fatal("the master's build was asked for a machine that runs it")
	}
	installed := runner.Beat{Version: r.Version, Wire: runner.Wire, MinWire: runner.MinWire, Platform: runner.Platform(), App: &runner.App{Version: "0.1.16", Channel: "canary"}}
	if u := appUpdate(installed); u == nil || *u != (runner.AppUpdate{Version: "0.1.16"}) || r.appAsks["n1"] != "" {
		t.Fatalf("installed: %+v, asked %q", u, r.appAsks["n1"])
	}
	r.DB.Exec("UPDATE nodes SET person = 1 WHERE id = 'n1'")
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: "idle"}) {
		t.Fatalf("the owner's Mac: %+v", u)
	}
	r.Version = "0.1.17+5d6e7f8" // the master moved: its Mac follows
	if u := appUpdate(installed); u == nil || *u != (runner.AppUpdate{Version: "0.1.17", Install: "idle"}) {
		t.Fatalf("after the master moved: %+v", u)
	}
	if u := appUpdate(runner.Beat{App: &runner.App{Version: "0.1.15"}}); u != nil {
		t.Fatalf("an app that reads no updates: %+v", u)
	}
	r.Version = "v1"
	if u := appUpdate(beat); u != nil {
		t.Fatalf("a master that runs no release: %+v", u)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.1.17", Channel: "canary"}}}
	if _, err := r.ask("n1", noWait); err == nil || !strings.Contains(err.Error(), "runs the main computer's build already") {
		t.Fatalf("nothing to update: %v", err)
	}
}

// An app ahead of the master is never taken back; a lent Mac behind installs the master's release by itself (idle) as its app allows,
// below the master's floor too, and another person's is offered no build unasked.
func TestALentMacNeverGoesBackAndFollowsTheMastersReleaseByItself(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.Version, r.Build = "0.1.16+1a2b3c4", buildOf(t)
	ahead := runner.Beat{Version: "v0", Wire: runner.Wire, MinWire: runner.MinWire, Platform: runner.Platform(), App: &runner.App{Version: "0.1.18", Channel: "stable"}}
	r.beats["n1"] = heard{at: now, beat: ahead}
	if u, _ := r.appUpdate("n1", ahead); u == nil || u.Install != "" || r.UpdateTo(ahead) != r.Version {
		t.Fatalf("an app ahead of the master: %+v, its Update %q", u, r.UpdateTo(ahead))
	}
	if _, err := r.ask("n1", noWait); err != nil || r.appAsks["n1"] != "" {
		t.Fatalf("an Update of an app ahead asks only the build: %v, app %q", err, r.appAsks["n1"])
	}
	delete(r.updates, "n1")
	behind := runner.Beat{Version: "v0", Wire: runner.Wire, MinWire: runner.MinWire, Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Channel: "stable"}}
	if u, _ := r.appUpdate("n1", behind); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: runner.InstallIdle}) {
		t.Fatalf("within the wire window: %+v", u)
	}
	if o := r.offer("n1", behind); o != nil {
		t.Fatalf("another person's machine offered the build unasked: %+v", o)
	}
	old := behind
	old.Wire, old.MinWire = 0, 0
	if u, _ := r.appUpdate("n1", old); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: runner.InstallIdle}) {
		t.Fatalf("below the floor: %+v", u)
	}
	r.beats["n2"] = heard{at: now.Add(-OfflineAfter - time.Second), beat: behind}
	if got := r.AppVersions(); len(got) != 1 || got[0] != "0.1.18" {
		t.Fatalf("the online apps' versions: %v", got)
	}
}

// The owner's Mac whose app can install the master's release is offered no build besides until its Update asks.
func TestAMacWhoseAppInstallsTheReleaseIsOfferedNoBuildByItself(t *testing.T) {
	r := registry(t)
	r.Version, r.Build = "0.1.16+1a2b3c4", buildOf(t)
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0)",
		"UPDATE nodes SET person = 1 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	behind := runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Channel: "stable"}}
	if o := r.offer("n1", behind); o != nil {
		t.Fatalf("offered the build besides the release: %+v", o)
	}
	behind.App.Channel = "" // an app that reads no updates installs nothing
	if o := r.offer("n1", behind); o == nil {
		t.Fatal("no build for a Mac whose app installs nothing")
	}
}

// A press reaches the presser's other machines: one on the master's own waits until the master runs another version, then each is asked
// as at its own press once heard, offline ones included; another person's is left alone.
func TestAPressReachesThePersonsOtherMachinesOnceTheMainOneMoved(t *testing.T) {
	r := registry(t)
	r.Self, r.Version, r.Build = "main", "v1", buildOf(t)
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0), (2, 'Kim', 'member', 0)",
		"INSERT INTO nodes(id, joined_at, person) VALUES('main', 0, 1), ('kims', 0, 2)", "UPDATE nodes SET person = 1 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	var asked []string
	r.PressAsked = func(node string) { asked = append(asked, node) }
	if carried, err := r.CarryPress("main"); err != nil || !slices.Equal(carried, []string{"n1"}) {
		t.Fatal(carried, err)
	}
	for _, c := range []struct {
		node string
		want bool
	}{{"n1", true}, {"kims", false}, {"main", false}} {
		if _, ok, err := db.Meta(r.DB, pressPrefix+c.node); err != nil || ok != c.want {
			t.Fatalf("%s waits: %v %v", c.node, ok, err)
		}
	}
	behind := runner.Beat{Version: "v0", Platform: runner.Platform()}
	if r.askPressed("n1", behind) {
		t.Fatal("asked before the main computer moved")
	}
	r.Version = "v2"
	if !r.askPressed("n1", behind) || !r.updates["n1"] {
		t.Fatalf("not asked once the main computer moved: %v", r.updates)
	}
	link := &rpc.Conn{}
	r.links["n1"] = link
	reply, err := r.heartbeat(link, map[string]any{"version": "v0", "platform": runner.Platform()})
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := reply.(map[string]any)["build"].(*runner.BuildOffer); o == nil || !o.Now {
		t.Fatalf("the answer: %v", reply)
	}
	if _, ok, _ := db.Meta(r.DB, pressPrefix+"n1"); ok {
		t.Fatal("the press waits on after it was handed over")
	}
	if _, err := r.heartbeat(link, map[string]any{"version": "v0", "platform": runner.Platform()}); err != nil || !slices.Equal(asked, []string{"n1"}) {
		t.Fatalf("the press is heard of once, when handed over: %v %v", asked, err)
	}
	if _, err := r.CarryPress("n1"); err != nil {
		t.Fatal(err)
	}
	if from, ok, _ := db.Meta(r.DB, pressPrefix+"main"); ok {
		t.Fatalf("the main computer is pressed by itself only: %q", from)
	}
}

// An Update that asks only the app is handed over by the heartbeat answer that tells it to install now, or by one that shows it on the
// master's release already; an answer that only tells the app the master's release hands nothing over.
func TestAnAppOnlyUpdateIsHandedOverByInstallNowOrByTheAppOnTheRelease(t *testing.T) {
	r := registry(t)
	r.Version = "0.2.0+1a2b3c4" // no Build: the runner can take only the app's update
	link := &rpc.Conn{}
	r.links["n1"] = link
	behind := map[string]any{"version": "v0", "platform": runner.Platform(), "app": map[string]any{"version": "0.1.0", "channel": "stable"}}
	r.Hear("n1", runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.0", Channel: "stable"}}, time.Now())
	if reply, err := r.heartbeat(link, behind); err != nil || len(r.handed["n1"]) != 0 {
		t.Fatalf("unasked: %v %v", reply, err)
	}
	for _, c := range []struct {
		name string
		beat map[string]any
		want string
	}{
		{"told to install now", behind, "now"},
		{"on the release already", map[string]any{"version": "v0", "platform": runner.Platform(), "app": map[string]any{"version": "0.2.0", "channel": "stable"}}, ""},
	} {
		r.Hear("n1", runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.0", Channel: "stable"}}, time.Now())
		done := make(chan error, 1)
		go func() { done <- r.UpdateNode("n1") }()
		waitHanded(t, r, 1)
		reply, err := r.heartbeat(link, c.beat)
		if u, _ := reply.(map[string]any)["app_update"].(*runner.AppUpdate); err != nil || u == nil || u.Install != c.want {
			t.Fatalf("%s: the answer %v %v", c.name, reply, err)
		}
		if err := <-done; err != nil {
			t.Fatalf("%s: not handed over: %v", c.name, err)
		}
	}
}

// An Update answers once a heartbeat answer to the runner hands it over; with none in UpdateWait it is refused and the ask dropped, so
// the machine does not update after the refusal.
func TestAnUpdateAnswersOnceAHeartbeatHandsItOver(t *testing.T) {
	r := registry(t)
	r.Build = buildOf(t)
	link := &rpc.Conn{}
	r.links["n1"] = link
	r.Hear("n1", runner.Beat{Version: "v0", Platform: runner.Platform()}, time.Now())
	done := make(chan error, 1)
	go func() { done <- r.UpdateNode("n1") }()
	waitHanded(t, r, 1)
	select {
	case err := <-done:
		t.Fatalf("answered before a heartbeat handed it over: %v", err)
	default:
	}
	reply, err := r.heartbeat(link, map[string]any{"version": "v0", "platform": runner.Platform()})
	if err != nil || reply.(map[string]any)["build"] == nil {
		t.Fatalf("the heartbeat's answer: %v %v", reply, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("handed over, yet: %v", err)
	}

	r2 := registry(t)
	r2.Version, r2.Build, r2.UpdateWait = "0.2.0+1a2b3c4", buildOf(t), 20*time.Millisecond
	r2.Hear("n1", runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.0", Channel: "stable"}}, time.Now())
	if err := r2.UpdateNode("n1"); err == nil || !strings.Contains(err.Error(), "no heartbeat from it took the update") {
		t.Fatalf("no heartbeat: %v", err)
	}
	if r2.updates["n1"] || r2.appAsks["n1"] != "" || len(r2.handed["n1"]) != 0 {
		t.Fatalf("the ask was kept after the refusal: %v %q %d", r2.updates["n1"], r2.appAsks["n1"], len(r2.handed["n1"]))
	}
	r2.UpdateWait = 2 * time.Second // two Updates at once: the first to time out keeps the ask for the other
	first := make(chan error, 1)
	go func() { first <- r2.UpdateNode("n1") }()
	waitHanded(t, r2, 1)
	time.Sleep(time.Second)
	second := make(chan error, 1)
	go func() { second <- r2.UpdateNode("n1") }()
	waitHanded(t, r2, 2)
	if err := <-first; err == nil {
		t.Fatal("the first Update was not refused")
	}
	r2.mu.Lock()
	kept := r2.appAsks["n1"]
	r2.mu.Unlock()
	if kept != "0.2.0" {
		t.Fatalf("the first Update's timeout dropped the ask the second waits on: %q", kept)
	}
	r2.handOver("n1")
	if err := <-second; err != nil {
		t.Fatalf("the second Update: %v", err)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Version: "0.1.0", Ready: "0.3.0", Channel: "stable"}}); got != "0.2.0" {
		t.Fatalf("another platform with its app behind: %q", got)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v0", Platform: runner.Platform()}); got != r2.Version {
		t.Fatalf("the master's platform on another build: %q", got)
	}
	if got := r2.UpdateTo(runner.Beat{Version: r2.Version, Platform: runner.Platform(), App: &runner.App{Version: "0.2.0", Ready: "0.4.0", Channel: "stable"}}); got != "" {
		t.Fatalf("the master's build and release, its own channel newer: %q", got)
	}
}

// waitHanded waits until n Updates of n1 wait for a hand-over.
func waitHanded(t *testing.T, r *Registry, n int) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		r.mu.Lock()
		got := len(r.handed["n1"])
		r.mu.Unlock()
		if got == n {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%d Updates wait, not %d", got, n)
		}
	}
}
