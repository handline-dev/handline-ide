package screen

import (
	"context"
	"strings"
	"testing"
)

var finder = Window{ID: 7, App: "Finder", Bundle: "com.apple.finder", PID: 100}

// A control ask names its kind; Allow lasts until the agent's Stop, so a second control asks nothing, and ending it asks again.
func TestAControlAllowLastsUntilStop(t *testing.T) {
	e, _ := env(t, granted)
	asks := allowing(e, Answer{Allow: true})
	for range 2 {
		if err := e.AllowControl(context.Background(), "a1", "k", "click", finder); err != nil {
			t.Fatal(err)
		}
	}
	if len(*asks) != 1 || (*asks)[0].Kind != KindControl {
		t.Fatalf("asks %+v", *asks)
	}
	if err := e.AllowControl(context.Background(), "a2", "k", "click", finder); err != nil || len(*asks) != 2 {
		t.Fatalf("another agent: %v, asks %d", err, len(*asks))
	}
	e.EndControl("a1")
	if err := e.AllowControl(context.Background(), "a1", "k", "click", finder); err != nil || len(*asks) != 3 {
		t.Fatalf("after Stop: %v, asks %d", err, len(*asks))
	}
	allowing(e, Answer{Note: "no"})
	e.EndControl("a1")
	if err := e.AllowControl(context.Background(), "a1", "k", "click", finder); err == nil || !strings.Contains(err.Error(), "the control of Finder was not allowed: no") {
		t.Fatalf("denied: %v", err)
	}
}

// An always entry keeps its kind: a capture entry still asks for control, a control entry covers capture, and a capture answer never
// takes a control entry down.
func TestAlwaysKeepsTheKindPerApp(t *testing.T) {
	e, ran := env(t, granted)
	entry := AlwaysApp{Bundle: "com.apple.finder", Signer: "apple", Name: "Finder", Since: 1}
	if err := allowAlways(e.Home, entry); err != nil {
		t.Fatal(err)
	}
	asks := allowing(e, Answer{Allow: true})
	if err := e.AllowControl(context.Background(), "a1", "k", "click", finder); err != nil || len(*asks) != 1 {
		t.Fatalf("capture entry: %v, asks %d", err, len(*asks))
	}
	entry.Kind = KindControl
	if err := allowAlways(e.Home, entry); err != nil {
		t.Fatal(err)
	}
	entry.Kind = KindCapture
	if err := allowAlways(e.Home, entry); err != nil {
		t.Fatal(err)
	}
	if apps, _ := Always(e.Home); len(apps) != 1 || apps[0].Kind != KindControl {
		t.Fatalf("always %+v", apps)
	}
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err != nil || len(*asks) != 1 || captures(*ran) != 1 {
		t.Fatalf("capture under control entry: %v, asks %d", err, len(*asks))
	}
	e.EndControl("a1")
	if err := e.AllowControl(context.Background(), "a3", "k", "click", finder); err != nil || len(*asks) != 1 {
		t.Fatalf("control entry: %v, asks %d", err, len(*asks))
	}
}

// Password managers and the system's security apps are never driven, whatever a person would answer.
func TestSomeAppsAreNeverDriven(t *testing.T) {
	e, _ := env(t, granted)
	asks := allowing(e, Answer{Allow: true})
	for _, b := range []string{"com.1password.1password", "com.agilebits.onepassword7", "com.bitwarden.desktop", "org.keepassxc.keepassxc",
		"com.apple.keychainaccess", "com.apple.Passwords", "com.apple.SecurityAgent", "com.apple.systempreferences"} {
		if err := e.AllowControl(context.Background(), "a1", "k", "click", Window{App: "X", Bundle: b, PID: 1}); err == nil {
			t.Errorf("%s was allowed", b)
		}
	}
	if len(*asks) != 0 || RefuseApp("com.apple.finder") != "" || RefuseApp("") != "" {
		t.Fatalf("asks %d", len(*asks))
	}
}

func TestQuitLogOutLockAndForceQuitKeysAreRefused(t *testing.T) {
	for _, c := range []string{"cmd+q", "Command+Q", "cmd+shift+q", "cmd+opt+shift+q", "ctrl+cmd+q", "cmd+option+escape", "ctrl+power", "ctrl+cmd+eject", "cmd+opt+eject", "command-q", "⌘q", "⌃⌘Q", "⌥⌘⎋", "win+q", "cmd,q", "cmd+q+x"} {
		if RefuseKeys(c) == "" {
			t.Errorf("%s was not refused", c)
		}
	}
	for _, c := range []string{"cmd+w", "q", "escape", "cmd+shift+4", "return", "cmd+a", "shift+q"} {
		if r := RefuseKeys(c); r != "" {
			t.Errorf("%s refused: %s", c, r)
		}
	}
}
