package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/testfiles"
)

// A device names its platform, name, id and the app launched last; a runner's agent's is not known here.
func TestScreenAboutNamesTheDevice(t *testing.T) {
	t.Parallel()
	e, _ := devicesFor(t, "a1", "far")
	d := &Daemon{cfg: Config{Home: e.Home}, screens: &screenpipe.Hub{}, webtabs: webtab.New()}
	if got := fmt.Sprint(d.screenAbout("a1", sim.Source)); got != "map[device:Phone a1 platform:ios udid:D-a1]" {
		t.Errorf("the device: %s", got)
	}
	b := e.Cast("a1")
	if err := e.Launch(b, "com.example.app"); err != nil {
		t.Fatal(err)
	}
	if got := d.screenAbout("a1", sim.Source)["app"]; got != "com.example.app" {
		t.Errorf("the app launched: %q", got)
	}
	if got := d.screenAbout("a1", "browser"); got != nil {
		t.Errorf("no browser runs: %v", got)
	}
	d.screens.Node = func(agent string) string {
		if agent == "far" {
			return "n2"
		}
		return ""
	}
	if got := d.screenAbout("far", sim.Source); got != nil {
		t.Errorf("a runner's agent's device: %v", got)
	}
}

type fakeWindows struct {
	fakeScreens
	agents []string
}

func (f *fakeWindows) Windows() []string { return f.agents }

// The window an agent captured is let go once its session closes, or the agent is gone.
func TestAWindowIsLetGoWhenItsSessionCloses(t *testing.T) {
	t.Parallel()
	db, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for agent, closed := range map[string]any{"live": nil, "stopped": 5} {
		if _, err := db.Exec("INSERT INTO agent_state (agent, state, updated, closed_at) VALUES (?, 'IDLE', 0, ?)", agent, closed); err != nil {
			t.Fatal(err)
		}
	}
	screens := &fakeWindows{agents: []string{"live", "stopped", "retired"}}
	sweepWindows(db, screens)
	if got := slices.Sorted(slices.Values(screens.closed)); !slices.Equal(got, []string{"retired", "stopped"}) {
		t.Errorf("let go %v", got)
	}
}

// A browser whose follow cannot start is not asked again on each view: only once its state file changes, or the agent acts.
func TestAFailedPageFollowWaitsForAChange(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	d := &Daemon{cfg: Config{Home: home}, screens: &screenpipe.Hub{}, webtabs: webtab.New()}
	dir := browser.AgentDir(home, "a1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(browser.StateFile(dir), []byte(`{"pid":1,"port":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	follow := func() *pageFollow { d.pages.mu.Lock(); defer d.pages.mu.Unlock(); return d.pages.on["a1"] }
	failed := func() bool {
		d.pages.mu.Lock()
		defer d.pages.mu.Unlock()
		pf := d.pages.on["a1"]
		return pf != nil && pf.failed
	}
	if got := d.screenAbout("a1", "browser"); got != nil {
		t.Fatalf("no browser answers: %v", got)
	}
	testfiles.Until(t, "the follow failed", 5*time.Second, 10*time.Millisecond, failed)
	first := follow()
	d.screenAbout("a1", "browser")
	if follow() != first {
		t.Error("a view asked again while nothing changed")
	}
	d.pokePage("a1")
	if follow() != nil {
		t.Error("an act lets the next view try again")
	}
	d.screenAbout("a1", "browser")
	testfiles.Until(t, "the follow failed again", 5*time.Second, 10*time.Millisecond, failed)
	d.pages.stopAll()
	if d.screenAbout("a1", "browser") != nil || follow() != nil {
		t.Error("a closed daemon follows nothing")
	}
}

// The own browser's page is named from its follow, with where its history goes and whether it loads, read again when the page moves.
func TestTheOwnBrowsersPageIsFollowed(t *testing.T) {
	engine := os.Getenv("HANDLINE_TEST_CHROME")
	if engine == "" {
		t.Skip("HANDLINE_TEST_CHROME names no Chrome")
	}
	tmp, err := os.MkdirTemp("/tmp", "hlc") // short: Chrome's socket under it must fit a unix socket path; what Chrome leaves goes with it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	home := t.TempDir()
	changed := make(chan string, 64)
	d := &Daemon{cfg: Config{Home: home}, screens: &screenpipe.Hub{Changed: func(a string) { changed <- a }}, webtabs: webtab.New()}
	d.screens.About = d.screenAbout
	dir := browser.AgentDir(home, "a1")
	const shown = false
	b, err := browser.Ensure(dir, engine, shown)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { browser.Close(dir) })
	t.Cleanup(d.pages.stopAll)
	d.screenAbout("a1", "browser")
	testfiles.Until(t, "the page named", 10*time.Second, 20*time.Millisecond, func() bool {
		return d.screenAbout("a1", "browser")["url"] != ""
	})
	p, err := b.Page()
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.Open("data:text/html,<title>Two</title>"); err != nil {
		t.Fatal(err)
	}
	testfiles.Until(t, "the move read", 10*time.Second, 20*time.Millisecond, func() bool {
		a := d.screenAbout("a1", "browser")
		return a["title"] == "Two" && a["can_back"] == true && a["can_forward"] == false && a["loading"] == false
	})
}
