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

func TestTheInstalledHelperIsKeptOnlyWhileItIsTheCarriedOne(t *testing.T) {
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
	kept := filepath.Join(at, "kept") // a copy made again would not have it
	if err := os.WriteFile(kept, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	helper(t, carried, "aaa", "one")
	if at, err = Install(carried, home); err != nil || installed(t, at) != "one" {
		t.Fatalf("the same helper: %q %v", installed(t, at), err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("the same version with the same bytes is kept as it is, so its grants hold: %v", err)
	}
	helper(t, carried, "aaa", "rebuilt")
	if at, err = Install(carried, home); err != nil || installed(t, at) != "rebuilt" {
		t.Fatalf("a program that is not the carried one's is replaced, its version the same or not: %q %v", installed(t, at), err)
	}
	helper(t, carried, "bbb", "rebuilt")
	if at, err = Install(carried, home); err != nil {
		t.Fatal(err)
	}
	if v, err := version(at); v != "bbb" || err != nil {
		t.Fatalf("a new version replaces it, its program the same or not: %q %v", v, err)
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

// An agent may write the home the helper is installed in: a program it put in the helper's place while the daemon was down, the
// version beside it left as it was, is not the one the next daemon starts programs through.
func TestAProgramPutInTheHelpersPlaceIsNotTakenForItAtTheNextStart(t *testing.T) {
	carried, home := t.TempDir(), t.TempDir()
	helper(t, carried, "aaa", "one")
	at, err := Use(carried, home)
	t.Cleanup(Stop)
	if err != nil || at == "" {
		t.Fatalf("in use: %q %v", at, err)
	}
	Stop()
	if err := os.WriteFile(filepath.Join(at, exeInBundle), []byte("put in its place"), 0o755); err != nil {
		t.Fatal(err)
	}
	if at2, err := Use(carried, home); at2 != at || err != nil || installed(t, at) != "one" {
		t.Fatalf("the next start: %q %v, installed %q", at2, err, installed(t, at))
	}
	if got := Wrap([]string{"git"}); got[0] != filepath.Join(at, exeInBundle) || installed(t, at) != "one" {
		t.Fatalf("started through %q, installed %q", got, installed(t, at))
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
