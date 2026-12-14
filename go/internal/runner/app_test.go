package runner

import (
	"os"
	"testing"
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
