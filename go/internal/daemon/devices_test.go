package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/kit/store"
)

type fakeScreens struct {
	mu      sync.Mutex
	watched map[string]bool
	closed  []string
}

func (f *fakeScreens) Watched(agent, source string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return source == sim.Source && f.watched[agent]
}

func (f *fakeScreens) Closed(agent, _ string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = append(f.closed, agent)
}

// devicesFor is a home whose simulators are held, one per agent, and the simulators shut down so far.
func devicesFor(t *testing.T, agents ...string) (e *sim.Env, shut func() []string) {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "sim", "devices"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, a := range agents {
		data, _ := json.Marshal(sim.Booted{Platform: "ios", ID: "D-" + a, Name: "Phone " + a, Agent: a})
		if err := os.WriteFile(filepath.Join(home, "sim", "devices", "ios-D-"+a+".json"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var down []string
	e = &sim.Env{Home: home, Run: func(name string, args ...string) ([]byte, error) {
		if c := strings.Join(args, " "); strings.HasPrefix(c, "simctl shutdown ") {
			mu.Lock()
			down = append(down, strings.TrimPrefix(c, "simctl shutdown D-"))
			mu.Unlock()
		}
		return nil, nil
	}}
	return e, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Sorted(slices.Values(down)) }
}

func held(e *sim.Env) []string {
	var out []string
	for _, b := range e.All() {
		out = append(out, b.Agent)
	}
	return slices.Sorted(slices.Values(out))
}

// A restart's session keeps its agent's simulators; a stop past the grace or a retire shuts them down, except one a person watches.
func TestARestartKeepsItsSimulatorsAndAStopOrRetireShutsThemDown(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	const now = 100000
	for agent, closed := range map[string]any{"live": nil, "restarting": now - 30, "stopped": now - devicesGraceS - 1, "watched": now - devicesGraceS - 1} {
		if _, err := db.Exec("INSERT INTO agent_state (agent, state, updated, closed_at) VALUES (?, 'IDLE', 0, ?)", agent, closed); err != nil {
			t.Fatal(err)
		}
	}
	e, shut := devicesFor(t, "live", "restarting", "stopped", "watched", "retired", "retired-watched")
	screens := &fakeScreens{watched: map[string]bool{"watched": true, "retired-watched": true}}
	sweepDevices(db, e, screens, now, nil)
	if got := shut(); !slices.Equal(got, []string{"retired", "stopped"}) {
		t.Fatalf("shut down %v", got)
	}
	if got := held(e); !slices.Equal(got, []string{"live", "restarting", "retired-watched", "watched"}) {
		t.Fatalf("still held %v", got)
	}
	if got := slices.Sorted(slices.Values(screens.closed)); !slices.Equal(got, []string{"retired", "stopped"}) {
		t.Fatalf("screens closed %v", got)
	}
	screens.watched = nil // the person looked away: the next sweep takes them
	sweepDevices(db, e, screens, now, nil)
	if got := shut(); !slices.Equal(got, []string{"retired", "retired-watched", "stopped", "watched"}) {
		t.Fatalf("after the watch: shut down %v", got)
	}
}
