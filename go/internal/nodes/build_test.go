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

// A Mac app with a newer version ready is told to install it on Auto when it is the owner's, else once its Update was asked; Update
// is not refused for a machine on the master's build whose app has one ready, and the ask ends once none is ready.
func TestTheAppsReadyVersionIsInstalledOnAutoOrUpdate(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Ron', 'owner', 0), (2, 'Kim', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	r.Build = buildOf(t)
	auto := true
	r.BuildAuto = func() bool { return auto }
	beat := runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.1.16", Ready: "0.1.17"}}
	r.beats["n1"] = heard{at: now, beat: beat}
	if u := r.appUpdate("n1", beat); u != nil {
		t.Fatalf("another person's Mac, not asked: %+v", u)
	}
	if err := r.AskUpdate("n1"); err != nil {
		t.Fatalf("Update with an app version ready, on the master's build: %v", err)
	}
	if u := r.appUpdate("n1", beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.17"}) {
		t.Fatalf("asked: %+v", u)
	}
	if r.updates["n1"] {
		t.Fatal("the master's build was asked for a machine that runs it")
	}
	installed := runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.1.17"}}
	if u := r.appUpdate("n1", installed); u != nil || r.appAsks["n1"] != "" {
		t.Fatalf("installed: %+v, asked %q", u, r.appAsks["n1"])
	}
	r.DB.Exec("UPDATE nodes SET person = 1 WHERE id = 'n1'")
	if u := r.appUpdate("n1", beat); u == nil || *u != (runner.AppUpdate{Version: "0.1.17", Auto: true}) {
		t.Fatalf("the owner's Mac on Auto: %+v", u)
	}
	auto = false
	if u := r.appUpdate("n1", beat); u != nil {
		t.Fatalf("Manual: %+v", u)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.1.17"}}}
	if err := r.AskUpdate("n1"); err == nil || !strings.Contains(err.Error(), "runs the master's build already") {
		t.Fatalf("nothing to update: %v", err)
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
	r2.Build, r2.UpdateWait = buildOf(t), 20*time.Millisecond
	r2.Hear("n1", runner.Beat{Version: "v0", Platform: runner.Platform(), App: &runner.App{Version: "0.1", Ready: "0.2"}}, time.Now())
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
	if kept != "0.2" {
		t.Fatalf("the first Update's timeout dropped the ask the second waits on: %q", kept)
	}
	r2.handOver("n1")
	if err := <-second; err != nil {
		t.Fatalf("the second Update: %v", err)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v0", Platform: "plan9/mips", App: &runner.App{Ready: "0.2"}}); got != "0.2" {
		t.Fatalf("another platform with an app version ready: %q", got)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v0", Platform: runner.Platform()}); got != "v1" {
		t.Fatalf("the master's platform on another build: %q", got)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v1", Platform: runner.Platform(), App: &runner.App{Version: "0.3", Ready: "0.4"}}); got != "0.4" {
		t.Fatalf("the master's build with its app's update ready: %q", got)
	}
	if got := r2.UpdateTo(runner.Beat{Version: "v1", Platform: runner.Platform()}); got != "" {
		t.Fatalf("the master's build, nothing ready: %q", got)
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
