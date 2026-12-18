package agentstart

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func helper(t *testing.T, dir, ver, body string) {
	t.Helper()
	app := filepath.Join(dir, Bundle)
	if err := os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755); err != nil {
		t.Fatal(err)
	}
	plist := "<plist><dict><key>CFBundleVersion</key>\n\t<string>" + ver + "</string></dict></plist>"
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, exeInBundle), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
}

func installed(t *testing.T, at string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(at, exeInBundle))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestTheInstalledHelperIsReplacedOnlyWhenItsVersionChanges(t *testing.T) {
	carried, home := t.TempDir(), t.TempDir()
	if at, err := Install(carried, home); at != "" || err != nil {
		t.Fatalf("nothing carried installs nothing: %q %v", at, err)
	}
	helper(t, carried, "aaa", "one")
	at, err := Install(carried, home)
	if err != nil || at != filepath.Join(home, "agent-start", Bundle) || installed(t, at) != "one" {
		t.Fatalf("first install: %q %v", at, err)
	}
	if fi, err := os.Stat(filepath.Join(at, exeInBundle)); err != nil || fi.Mode()&0o100 == 0 {
		t.Fatalf("the program is not executable: %v %v", fi, err)
	}
	helper(t, carried, "aaa", "rebuilt")
	if at, err = Install(carried, home); err != nil || installed(t, at) != "one" {
		t.Fatalf("the same version is kept as it is, so its grants hold: %q %v", installed(t, at), err)
	}
	helper(t, carried, "bbb", "two")
	if at, err = Install(carried, home); err != nil || installed(t, at) != "two" {
		t.Fatalf("a new version replaces it: %q %v", installed(t, at), err)
	}
	if err := os.Remove(filepath.Join(at, exeInBundle)); err != nil {
		t.Fatal(err)
	}
	if at, err = Install(carried, home); err != nil || installed(t, at) != "two" {
		t.Fatalf("a copy missing its program is installed again: %v", err)
	}
}

func TestWrapStartsThroughTheHelperOnlyWhileOneIsInUse(t *testing.T) {
	argv := []string{"tmux", "new-session"}
	if got := Wrap(argv); !slices.Equal(got, argv) || App() != "" {
		t.Fatalf("no helper: %q", got)
	}
	carried, home := t.TempDir(), t.TempDir()
	if at, err := Use(carried, home); at != "" || err != nil || !slices.Equal(Wrap(argv), argv) {
		t.Fatalf("none carried or installed: %q %v", at, err)
	}
	helper(t, carried, "aaa", "one")
	at, err := Use(carried, home)
	t.Cleanup(Stop)
	if err != nil || App() != at {
		t.Fatalf("in use: %q %v", at, err)
	}
	if got := Wrap(argv); !slices.Equal(got, []string{filepath.Join(at, exeInBundle), "tmux", "new-session"}) {
		t.Fatalf("through the helper: %q", got)
	}
	if err := os.WriteFile(filepath.Join(at, exeInBundle), []byte("put in its place"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := Wrap(argv); got[0] != filepath.Join(at, exeInBundle) || installed(t, at) != "one" {
		t.Fatalf("a program put in the helper's place is replaced before it starts: %q %q", got, installed(t, at))
	}
	if err := os.RemoveAll(at); err != nil {
		t.Fatal(err)
	}
	if Wrap(argv); installed(t, at) != "one" {
		t.Fatal("a helper taken away is put back")
	}
	if err := os.RemoveAll(filepath.Join(carried, Bundle)); err != nil {
		t.Fatal(err)
	}
	if at2, err := Use(carried, home); at2 != at || err != nil {
		t.Fatalf("with none carried (a build taken from another machine) the installed one is used: %q %v", at2, err)
	}
	Stop()
	if got := Wrap(argv); !slices.Equal(got, argv) || App() != "" {
		t.Fatalf("stopped: %q", got)
	}
}
