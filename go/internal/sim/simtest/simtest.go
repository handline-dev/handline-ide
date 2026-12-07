// Package simtest is a home whose simulators are held, for tests of what shuts them down.
package simtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/internal/sim"
)

// Devices is a home whose simulators are held, one per agent, and the simulators shut down so far.
func Devices(t testing.TB, agents ...string) (e *sim.Env, shut func() []string) {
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
