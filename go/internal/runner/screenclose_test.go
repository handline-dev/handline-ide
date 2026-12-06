package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/sim"
)

// The master's close of a runner's agent's screen shuts it down on the runner: its browser and its devices.
func TestTheMastersCloseShutsTheScreenOnTheRunner(t *testing.T) {
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	state := browser.StateFile(browser.AgentDir(home, "bob"))
	device := filepath.Join(home, "sim", "devices", "ios-D1.json")
	data, _ := json.Marshal(sim.Booted{Platform: "ios", ID: "D1", Name: "Phone", Agent: "bob", Adopted: true}) // adopted: shut with no simulator call
	for path, b := range map[string][]byte{state: []byte(`{}`), device: data} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for source, path := range map[string]string{"browser": state, sim.Source: device} {
		got, err := r.serve("runner.screen.close", map[string]any{"agent": "bob", "source": source})
		if err != nil || got.(map[string]any)["accepted"] != true {
			t.Fatalf("closing %s: %v %v", source, got, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s still kept after its close: %v", source, err)
		}
	}
}
