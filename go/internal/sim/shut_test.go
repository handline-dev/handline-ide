package sim

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// A close shuts down the agent's own devices only: another agent's and one still booting are left running.
func TestACloseShutsOnlyTheAgentsBootedDevices(t *testing.T) {
	var down []string
	e := &Env{Home: t.TempDir(), Run: func(name string, args ...string) ([]byte, error) {
		if c := strings.Join(args, " "); strings.HasPrefix(c, "simctl shutdown ") {
			down = append(down, strings.TrimPrefix(c, "simctl shutdown "))
		}
		return nil, nil
	}}
	for _, b := range []*Booted{
		{Platform: "ios", ID: "MINE", Name: "a", Agent: "a1"},
		{Platform: "ios", ID: "OTHER", Name: "b", Agent: "a2"},
		{Platform: "ios", ID: "BOOTING", Name: "c", Agent: "a1", Booting: os.Getpid()},
	} {
		if err := e.save(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.shutAll("a1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(down, []string{"MINE"}) {
		t.Errorf("shut down %v, want only MINE", down)
	}
	var left []string
	for _, b := range e.All() {
		left = append(left, b.ID)
	}
	if !slices.Equal(left, []string{"OTHER", "BOOTING"}) {
		t.Errorf("held after the close %v", left)
	}
}
