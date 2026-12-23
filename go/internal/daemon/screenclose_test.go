package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/internal/webtab"
)

// screensOf puts a browser record and an adopted device (shut down with no simulator call) under home for each agent; open says which
// of agent's are still there.
func screensOf(t *testing.T, home string, agents ...string) (open func(agent string) []string) {
	t.Helper()
	devices := filepath.Join(home, "sim", "devices")
	if err := os.MkdirAll(devices, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		dir := browser.AgentDir(home, a)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(browser.StateFile(dir), []byte(`{}`), 0o644); err != nil {
			t.Fatal(err)
		}
		data, _ := json.Marshal(sim.Booted{Platform: "ios", ID: "D-" + a, Name: "Phone " + a, Agent: a, Adopted: true})
		if err := os.WriteFile(filepath.Join(devices, "ios-D-"+a+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return func(agent string) (out []string) {
		if _, err := os.Stat(browser.StateFile(browser.AgentDir(home, agent))); err == nil {
			out = append(out, "browser")
		}
		if _, err := os.Stat(filepath.Join(devices, "ios-D-"+agent+".json")); err == nil {
			out = append(out, sim.Source)
		}
		return out
	}
}

// A close of a browser lets go of the agent's web tab and closes its own browser; of a device, shuts its devices; of a window, nothing.
func TestTheDaemonClosesEachKindOfScreen(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	open := screensOf(t, home, "a1", "a2")
	var released []string
	shut := shutter(home, func(agent string) { released = append(released, agent) })
	both := []string{"browser", sim.Source}
	if err := shut("a1", "window"); err != nil || released != nil || !slices.Equal(open("a1"), both) {
		t.Errorf("a window closed %v, released %v, left %v", err, released, open("a1"))
	}
	if err := shut("a1", "browser"); err != nil || !slices.Equal(released, []string{"a1"}) || !slices.Equal(open("a1"), []string{sim.Source}) {
		t.Errorf("the browser closed %v, released %v, left %v", err, released, open("a1"))
	}
	if err := shut("a1", sim.Source); err != nil || len(released) != 1 || open("a1") != nil {
		t.Errorf("the devices closed %v, released %v, left %v", err, released, open("a1"))
	}
	if !slices.Equal(open("a2"), both) {
		t.Errorf("another agent's screens closed: left %v", open("a2"))
	}
	d := &Daemon{cfg: Config{Home: home}, webtabs: webtab.New()}
	if err := d.screenHub().Shut("a2", "browser"); err != nil || !slices.Equal(open("a2"), []string{sim.Source}) {
		t.Errorf("the daemon's own close %v, left %v", err, open("a2"))
	}
}
