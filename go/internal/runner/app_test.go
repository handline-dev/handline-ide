package runner

import (
	"os"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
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
	r.keepAppUpdate(map[string]any{"version": "0.1.17", "install": "idle", "updating": "0.1.18"}) // a field it does not know is dropped
	if b, err := os.ReadFile(AppUpdateFile(home)); err != nil || string(b) != `{"version":"0.1.17","install":"idle"}` {
		t.Fatalf("kept: %s %v", b, err)
	}
	r.keepAppUpdate(nil)
	if _, err := os.Stat(AppUpdateFile(home)); !os.IsNotExist(err) {
		t.Fatalf("an answer with no app_update left the kept one: %v", err)
	}
	r.keepAppUpdate(nil) // none to clear: no error logged, nothing made
}

// An install by itself (idle, due) is kept as none while an agent turn runs here, and written as asked as soon as none runs, before any
// heartbeat answer; one asked now is kept now.
func TestTheAppInstallsByItselfOnlyWhenNoTurnRuns(t *testing.T) {
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}, sessions: map[string]session{"bob": {Handle: "h1"}}, turns: &turns.Tracker{},
		changed: map[string]bool{}, turnSent: make(chan struct{}, 1)}
	r.turns.OnChange(r.tellTurn)
	read := func() string {
		t.Helper()
		b, err := os.ReadFile(AppUpdateFile(home))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	kept := func(install string) string {
		t.Helper()
		r.keepAppUpdate(map[string]any{"version": "0.1.17", "install": install})
		return read()
	}
	r.turns.Hook("bob", "UserPromptSubmit", map[string]any{}, 1)
	for _, install := range []string{InstallIdle, InstallDue} {
		if got := kept(install); got != `{"version":"0.1.17"}` {
			t.Fatalf("%s while a turn runs: %s", install, got)
		}
	}
	if got := kept(InstallNow); got != `{"version":"0.1.17","install":"now"}` {
		t.Fatalf("now while a turn runs: %s", got)
	}
	if got := kept(InstallDue); got != `{"version":"0.1.17"}` {
		t.Fatalf("due while a turn runs: %s", got)
	}
	r.turns.Hook("bob", "Stop", map[string]any{}, 2)
	if got := read(); got != `{"version":"0.1.17","install":"due"}` {
		t.Fatalf("due once the turn ended: %s", got)
	}
	r.turns.Hook("bob", "UserPromptSubmit", map[string]any{}, 3)
	if got := read(); got != `{"version":"0.1.17"}` {
		t.Fatalf("due once a turn started again: %s", got)
	}
}
