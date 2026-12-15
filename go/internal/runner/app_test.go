package runner

import (
	"os"
	"testing"
	"time"
)

// The heartbeat says the app its shell wrote; the answer's app_update is kept for the shell, and an answer without it clears it.
func TestTheAppAroundAnEngineGoesUpAndItsUpdateComesBackForTheShell(t *testing.T) {
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}}
	if appOf(home) != nil {
		t.Fatal("an app with no app.json")
	}
	if err := os.WriteFile(AppFile(home), []byte(`{"version":"0.1.16","ready":"0.1.17","channel":"nightly","own":"stable"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if a := appOf(home); a == nil || *a != (App{Version: "0.1.16", Ready: "0.1.17", Channel: "nightly", Own: "stable"}) {
		t.Fatalf("app: %+v", a)
	}
	if err := os.WriteFile(AppFile(home), []byte(`{"version":"0.1.16","ready":"0.1.17","progress":40}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if a := appOf(home); a == nil || a.Progress == nil || *a.Progress != 40 {
		t.Fatalf("the download's progress goes up with the app: %+v", a)
	}
	r.keepAppUpdate(map[string]any{"version": "0.1.17", "install": "idle", "newer": "0.1.18"})
	if b, err := os.ReadFile(AppUpdateFile(home)); err != nil || string(b) != `{"version":"0.1.17","install":"idle","newer":"0.1.18"}` {
		t.Fatalf("kept: %s %v", b, err)
	}
	r.keepAppUpdate(nil)
	if _, err := os.Stat(AppUpdateFile(home)); !os.IsNotExist(err) {
		t.Fatalf("an answer with no app_update left the kept one: %v", err)
	}
	r.keepAppUpdate(nil) // none to clear: no error logged, nothing made
}

// A heartbeat goes at once when the app's download percent moves, not at the next BeatEvery: a look that finds it unmoved waits on.
func TestAMovedDownloadPercentSendsTheHeartbeatAtOnce(t *testing.T) {
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home}, stop: make(chan struct{}), beatNow: make(chan struct{}, 1)}
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(AppFile(home), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"version":"0.1.16","progress":40}`)
	look := make(chan time.Time)
	due := make(chan bool)
	go func() { due <- r.beatDue(nil, look, appProgressOf(home)) }()
	look <- time.Now()
	select {
	case look <- time.Now(): // looked again: the unmoved percent sent none
	case <-due:
		t.Fatal("an unmoved percent sent a heartbeat")
	}
	write(`{"version":"0.1.16","progress":45}`) // the second look may read it already
	beat := false
	select {
	case look <- time.Now():
		beat = <-due
	case beat = <-due:
	}
	if !beat {
		t.Fatal("a moved percent sent no heartbeat")
	}
	go func() { due <- r.beatDue(nil, look, 45) }()
	close(r.stop)
	if <-due {
		t.Fatal("a stopped runner beat")
	}
}
