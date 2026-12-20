package nodes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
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
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ron', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 1 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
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
	if why := r.Takes("n1"); !strings.HasSuffix(why, "too old for this main computer: it starts again on the main computer's build once no agent turn runs there") {
		t.Fatalf("the owner's, taking it: %q", why)
	}
	r.DB.Exec("UPDATE nodes SET person = 2 WHERE id = 'n1'")
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("another person's machine: %+v", o)
	}
	if why := r.Takes("n1"); !strings.Contains(why, "update it to take work") {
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
	if why := r.Takes("n1"); !strings.Contains(why, "refused the main computer's build: its sha256 is x") {
		t.Fatalf("refused: %q", why)
	}
}

// A lent Mac's app is told the master's release, never its own channel's newest, and follows when the master moves: at once once its
// Update was asked, else by itself; the ask ends once it runs it.
func TestALentMacsAppInstallsTheMastersReleaseAndFollowsIt(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ron', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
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

// An app ahead of the master is never taken back; another person's lent Mac behind installs the master's release by itself (idle), or
// windows open or not when its wire is below the master's floor (due), and is offered no build unasked.
func TestALentMacNeverGoesBackAndFollowsTheMastersReleaseByItself(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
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
	if u, _ := r.appUpdate("n1", old); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: runner.InstallDue}) {
		t.Fatalf("below the floor: %+v", u)
	}
	r.beats["n2"] = heard{at: now.Add(-OfflineAfter - time.Second), beat: behind}
	if got := r.AppVersions(); len(got) != 1 || got[0] != "0.1.18" {
		t.Fatalf("the online apps' versions: %v", got)
	}
}

// With update_with_main on, a Mac of the master's person behind the master installs its release windows open or not (due), a row with
// no person read as the first owner's; another person's, a second owner included, still waits for no open window (idle), and an app on
// the master's release is told nothing to install.
func TestUpdateWithMainInstallsTheMainPersonsMacsWindowsOpenOrNot(t *testing.T) {
	r := registry(t)
	r.Self = "main"
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ann', 'owner', 0), (2, 'Kim', 'member', 0), (3, 'Lee', 'owner', 0)",
		"INSERT INTO nodes(id, joined_at) VALUES('main', 0)", "UPDATE nodes SET person = 1 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r.Version = "0.1.16+1a2b3c4"
	behind := runner.Beat{Version: r.Version, Wire: runner.Wire, MinWire: runner.MinWire, Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Channel: "stable"}}
	installed := behind
	installed.App = &runner.App{Version: "0.1.16", Channel: "stable"}
	install := func(b runner.Beat) string {
		t.Helper()
		u, _ := r.appUpdate("n1", b)
		if u == nil || u.Version != "0.1.16" {
			t.Fatalf("app_update: %+v", u)
		}
		return u.Install
	}
	if got := install(behind); got != runner.InstallIdle {
		t.Fatalf("off, the main person's Mac: %q", got)
	}
	if err := os.WriteFile(paths.ConfigFile(r.Home), []byte("update_with_main: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := install(behind); got != runner.InstallDue {
		t.Fatalf("on, the main person's Mac: %q", got)
	}
	if got := install(installed); got != "" {
		t.Fatalf("on, an app on the master's release: %q", got)
	}
	for _, c := range []struct{ person, want string }{{"2", runner.InstallIdle}, {"3", runner.InstallIdle}, {"NULL", runner.InstallDue}} {
		if _, err := r.DB.Exec("UPDATE nodes SET person = " + c.person + " WHERE id = 'n1'"); err != nil {
			t.Fatal(err)
		}
		if got := install(behind); got != c.want {
			t.Fatalf("on, a Mac of person %s: %q, want %q", c.person, got, c.want)
		}
	}
	if _, err := r.DB.Exec("UPDATE nodes SET person = 3 WHERE id = 'main'"); err != nil {
		t.Fatal(err)
	}
	if got := install(behind); got != runner.InstallIdle {
		t.Fatalf("on, the first owner's Mac under a master of another owner: %q", got)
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
