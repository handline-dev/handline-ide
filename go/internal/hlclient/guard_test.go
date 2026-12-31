package hlclient

import (
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

// liveEnv is a real-user home holding .handline, with no test root, no ALLOW_LIVE and the homes unset.
func liveEnv(t *testing.T) (live string) {
	t.Helper()
	user := t.TempDir()
	live = filepath.Join(user, ".handline")
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir()) // never where the guard looks: that is the user database's
	old := paths.RealUserHome
	paths.RealUserHome = func() string { return user }
	t.Cleanup(func() { paths.RealUserHome = old })
	for _, k := range []string{"HANDLINE_TEST_ROOT", "HANDLINE_ALLOW_LIVE", "HANDLINE_HOME",
		"HANDLINE_BIN"} {
		t.Setenv(k, "")
	}
	return live
}

func TestAnotherCheckoutIsRefusedTheLiveHome(t *testing.T) {
	live := liveEnv(t)
	t.Setenv("HANDLINE_BIN", filepath.Join(t.TempDir(), "clone", "bin", "hl"))
	why := LiveRefusal(live)
	if !strings.Contains(why, "not the checkout the installed hl runs") || !strings.Contains(why, "HANDLINE_ALLOW_LIVE=1") {
		t.Fatalf("live: %q", why)
	}
	if LiveRefusal(filepath.Join(live, "sub")) == "" {
		t.Fatal("a folder inside the live home is the live home")
	}
	if why := LiveRefusal(t.TempDir()); why != "" {
		t.Fatalf("any other home: %q", why)
	}
	t.Setenv("HANDLINE_ALLOW_LIVE", "1")
	if why := LiveRefusal(live); why != "" {
		t.Fatalf("allowed: %q", why)
	}
}

func TestTheInstalledCheckoutReachesTheLiveHome(t *testing.T) {
	live := liveEnv(t)
	here, _ := checkouts(live)
	t.Setenv("HANDLINE_BIN", filepath.Join(here, "bin", "hl"))
	if why := LiveRefusal(live); why != "" {
		t.Fatalf("installed: %q", why)
	}
}

func TestATestReachingTheLiveHomeIsRefusedEvenWhenAllowed(t *testing.T) {
	live := liveEnv(t)
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_ALLOW_LIVE", "1")
	if why := LiveRefusal(live); !strings.HasPrefix(why, "a test reached the real home") {
		t.Fatalf("got %q", why)
	}
}

func TestTheRealHomeComesFromTheUserDatabaseNotHOME(t *testing.T) {
	u, err := user.Current()
	if err != nil {
		t.Skip("no user database here:", err)
	}
	t.Setenv("HOME", t.TempDir())
	if got := paths.RealUserHome(); got != u.HomeDir {
		t.Fatalf("with HOME moved: %q, want %q", got, u.HomeDir)
	}
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	if why := LiveRefusal(filepath.Join(u.HomeDir, ".handline")); !strings.HasPrefix(why, "a test reached the real home") {
		t.Fatalf("a test with HOME moved still reaches the real home: %q", why)
	}
}

// keptSession is a joined Mac's session: HANDLINE_BIN is the home's kept build, and the hl on PATH is the installed app's, at <app>/bin/hl.
func keptSession(t *testing.T, live string) (app string) {
	t.Helper()
	app = t.TempDir()
	if err := os.MkdirAll(filepath.Join(app, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "bin", "hl"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(app, "bin"))
	t.Setenv("HANDLINE_BIN", filepath.Join(live, "build", "hl"))
	old := executable
	t.Cleanup(func() { executable = old })
	return app
}

func TestTheInstalledHlRunsInASessionCarryingTheKeptBuild(t *testing.T) {
	live := liveEnv(t)
	appHl := filepath.Join(keptSession(t, live), "bin", "hl")
	executable = func() (string, error) { return appHl, nil }
	if why := LiveRefusal(live); why != "" {
		t.Fatalf("the app's hl: %q", why)
	}
}

func TestAStrayCheckoutIsRefusedInASessionCarryingTheKeptBuild(t *testing.T) {
	live := liveEnv(t)
	keptSession(t, live)
	stray := filepath.Join(t.TempDir(), "clone", "go", "hl")
	executable = func() (string, error) { return stray, nil }
	if why := LiveRefusal(live); !strings.Contains(why, "not the checkout the installed hl runs") {
		t.Fatalf("a stray checkout: %q", why)
	}
}
