package nodes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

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

// A runner of the master's platform on another version is offered the master's build with Auto on if it is the owner's; else only
// once its Update was asked; another platform never, and keeps "update to take work".
func TestTheMastersBuildIsOfferedOnAutoOrUpdate(t *testing.T) {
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
	auto := true
	r.BuildAuto = func() bool { return auto }
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform()}}
	r.links["n1"] = nil
	o := r.offer("n1", r.beats["n1"].beat)
	if o == nil || o.Version != "v1" || len(o.Files) != 2 || o.Files[0].Name != "handlined" || o.Files[0].Size != int64(len("the handlined")) {
		t.Fatalf("auto: %+v", o)
	}
	if why := r.Takes("n1"); !strings.Contains(why, "starting again on the master's build") {
		t.Fatalf("auto, taking it: %q", why)
	}
	r.DB.Exec("UPDATE nodes SET person = 2 WHERE id = 'n1'")
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("auto, another person's machine: %+v", o)
	}
	r.DB.Exec("UPDATE nodes SET person = 1 WHERE id = 'n1'")
	auto = false
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("manual: %+v", o)
	}
	if why := r.Takes("n1"); !strings.Contains(why, "update to take work") {
		t.Fatalf("manual: %q", why)
	}
	if err := r.AskUpdate("n1"); err != nil {
		t.Fatal(err)
	}
	if o := r.offer("n1", r.beats["n1"].beat); o == nil {
		t.Fatal("manual, Update asked: no offer")
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: "plan9/mips"}}
	if o := r.offer("n1", r.beats["n1"].beat); o != nil {
		t.Fatalf("another platform: %+v", o)
	}
	if err := r.AskUpdate("n1"); err == nil || !strings.Contains(err.Error(), "install Handline there") {
		t.Fatalf("Update on another platform: %v", err)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0", Platform: runner.Platform(), BuildRefused: "its sha256 is x"}}
	if why := r.Takes("n1"); !strings.Contains(why, "refused the master's build: its sha256 is x") {
		t.Fatalf("refused: %q", why)
	}
}

// A runner stays off the master's build for good when it refused it, or is on another platform with no Mac app to bring it.
func TestWhatCannotTakeTheMastersBuild(t *testing.T) {
	r := registry(t)
	r.Version, r.Build = "0.43.0+1a2b3c4", buildOf(t)
	app := func(v string) *runner.App { return &runner.App{Version: v, Channel: "stable"} }
	for _, c := range []struct {
		name string
		beat runner.Beat
		want string
	}{
		{"on it", runner.Beat{Version: r.Version, Platform: "plan9/mips"}, ""},
		{"same platform", runner.Beat{Version: "v0", Platform: runner.Platform()}, ""},
		{"another platform", runner.Beat{Version: "v0", Platform: "plan9/mips"}, "install Handline there"},
		{"another platform, its app behind", runner.Beat{Version: "v0", Platform: "plan9/mips", App: app("0.42.0")}, ""},
		{"another platform, its app there and its engine starting", runner.Beat{Version: "v0", Platform: "plan9/mips", App: app("0.43.0")}, ""},
		{"it refused the build", runner.Beat{Version: "v0", Platform: runner.Platform(), BuildRefused: "its sha256 is x"}, "refused the master's build: its sha256 is x"},
		{"it refused the build, its app behind", runner.Beat{Version: "v0", Platform: runner.Platform(), BuildRefused: "x", App: app("0.42.0")}, ""},
	} {
		if got := r.CannotTake(c.beat); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A lent Mac's app is told the master's release, never its own channel's newest, and follows when the master moves: at once once its
// Update was asked, on Auto when it is the owner's, else only told; the ask ends once it runs it. Each answer says the master's newer.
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
	newer := "0.1.20"
	r.AppNewer = func() string { return newer }
	auto := true
	r.BuildAuto = func() bool { return auto }
	appUpdate := func(b runner.Beat) *runner.AppUpdate {
		u, _ := r.appUpdate("n1", b)
		return u
	}
	beat := runner.Beat{Version: r.Version, Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Ready: "0.1.18", Channel: "canary"}}
	r.beats["n1"] = heard{at: now, beat: beat}
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Newer: "0.1.20"}) {
		t.Fatalf("another person's Mac, not asked: %+v", u)
	}
	if got := r.UpdateTo(beat); got != "0.1.16" {
		t.Fatalf("its Update installs %q, not the master's release", got)
	}
	if err := r.AskUpdate("n1"); err != nil {
		t.Fatalf("Update of an app behind the master, on the master's build: %v", err)
	}
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: "now", Newer: "0.1.20"}) {
		t.Fatalf("asked: %+v", u)
	}
	if u := appUpdate(beat); u == nil || u.Install != "now" {
		t.Fatalf("an ask is kept until the app runs the release: %+v", u)
	}
	if _, handed := r.appUpdate("n1", runner.Beat{}); handed || r.appAsks["n1"] != "" {
		t.Fatal("an ask outlived a beat with no app")
	}
	if err := r.AskUpdate("n1"); err != nil {
		t.Fatal(err)
	}
	if r.updates["n1"] {
		t.Fatal("the master's build was asked for a machine that runs it")
	}
	installed := runner.Beat{Version: r.Version, Platform: runner.Platform(), App: &runner.App{Version: "0.1.16", Channel: "canary"}}
	newer = ""
	if u := appUpdate(installed); u == nil || *u != (runner.AppUpdate{Version: "0.1.16"}) || r.appAsks["n1"] != "" {
		t.Fatalf("installed: %+v, asked %q", u, r.appAsks["n1"])
	}
	r.DB.Exec("UPDATE nodes SET person = 1 WHERE id = 'n1'")
	if u := appUpdate(beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: "idle"}) {
		t.Fatalf("the owner's Mac on Auto: %+v", u)
	}
	r.Version = "0.1.17+5d6e7f8" // the master moved: its Mac follows
	if u := appUpdate(installed); u == nil || *u != (runner.AppUpdate{Version: "0.1.17", Install: "idle"}) {
		t.Fatalf("after the master moved: %+v", u)
	}
	auto = false
	if u := appUpdate(installed); u == nil || u.Install != "" {
		t.Fatalf("Manual: %+v", u)
	}
	if u := appUpdate(runner.Beat{App: &runner.App{Version: "0.1.15"}}); u != nil {
		t.Fatalf("an app that reads no updates: %+v", u)
	}
	r.Version = "v1"
	if u := appUpdate(beat); u != nil {
		t.Fatalf("a master that runs no release: %+v", u)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.1.17", Channel: "canary"}}}
	if err := r.AskUpdate("n1"); err == nil || !strings.Contains(err.Error(), "runs the master's build already") {
		t.Fatalf("nothing to update: %v", err)
	}
}

// An app ahead of the master is never taken back; a cluster update on the master's release has a lent Mac take the master's build and
// release at once, Manual or another person's, and each answer names it; one on a release the master does not run yet only names it.
func TestALentMacNeverGoesBackAndTakesAClusterUpdateAtOnce(t *testing.T) {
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
	r.BuildAuto = func() bool { return false }
	updating := ""
	r.Updating = func() string { return updating }
	ahead := runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.18", Channel: "stable"}}
	r.beats["n1"] = heard{at: now, beat: ahead}
	if u, _ := r.appUpdate("n1", ahead); u == nil || u.Install != "" || r.UpdateTo(ahead) != r.Version {
		t.Fatalf("an app ahead of the master: %+v, its Update %q", u, r.UpdateTo(ahead))
	}
	if err := r.AskUpdate("n1"); err != nil || r.appAsks["n1"] != "" {
		t.Fatalf("an Update of an app ahead asks only the build: %v, app %q", err, r.appAsks["n1"])
	}
	delete(r.updates, "n1")
	behind := runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1.15", Channel: "stable"}}
	updating = "0.1.18" // the master has yet to get there
	if u, _ := r.appUpdate("n1", behind); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Updating: "0.1.18"}) {
		t.Fatalf("before the master runs it: %+v", u)
	}
	if o := r.offer("n1", behind); o != nil {
		t.Fatalf("the master's old build offered during its own update: %+v", o)
	}
	updating = "0.1.16"
	if u, _ := r.appUpdate("n1", behind); u == nil || *u != (runner.AppUpdate{Version: "0.1.16", Install: "now", Updating: "0.1.16"}) {
		t.Fatalf("once the master runs it: %+v", u)
	}
	if o := r.offer("n1", behind); o == nil {
		t.Fatal("the master's build not offered at once in its cluster update")
	}
	if u, _ := r.appUpdate("n1", ahead); u == nil || u.Install != "" {
		t.Fatalf("an app ahead in a cluster update on the master's release: %+v", u)
	}
	r.beats["n2"] = heard{at: now.Add(-OfflineAfter - time.Second), beat: behind}
	if got := r.AppVersions(); len(got) != 1 || got[0] != "0.1.18" {
		t.Fatalf("the online apps' versions: %v", got)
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
	r.BuildAuto = func() bool { return false }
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
