package lifecycle

import (
	"os"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// On a machine two people share, one person's session may neither read nor write what is the other's: their agents' folders, their
// accounts' folders and their person folder with the private store in it; and none of its own.
func TestASessionMayNotReadOrWriteAnotherPersonsFolders(t *testing.T) {
	r := newLaunchRig(t)
	teamtest.Set(t, r.l.Home, "bob", "vendor", "claude", "model", "m1", "effort", "high")
	owns(t, r, "p2", "ann")
	owns(t, r, "p3", "bob")
	teamtest.Account(t, r.l.Home, "theirs")
	if _, err := r.l.Q.Exec("UPDATE accounts SET owner = CASE name WHEN 'main' THEN 'p2' ELSE 'p3' END WHERE name IN ('main', 'theirs')"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.PersonDir(r.l.Home, "p9"), 0o700); err != nil { // someone no longer listed
		t.Fatal(err)
	}
	annKey, _ := paths.AgentKeyIn(r.l.Q, "ann")
	bobKey, _ := paths.AgentKeyIn(r.l.Q, "bob")
	of := func(agent string) Confined {
		t.Helper()
		c, err := r.l.Confinement(agent, "", fakeDriver{vendor: "claude"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	theirs := []string{paths.AgentsDir(r.l.Home) + "/" + bobKey, paths.AccountDir(r.l.Home, "theirs"), paths.PersonDir(r.l.Home, "p3"), paths.PersonDir(r.l.Home, "p9")}
	mine := []string{paths.AgentsDir(r.l.Home) + "/" + annKey, paths.AccountDir(r.l.Home, "main"), paths.PersonDir(r.l.Home, "p2")}
	c := of("ann")
	for _, list := range [][]string{c.Hide, c.DenyWrite} {
		for _, path := range theirs {
			if !slices.Contains(list, path) {
				t.Errorf("ann's session may touch %s: %v", path, list)
			}
		}
		for _, path := range mine {
			if slices.Contains(list, path) {
				t.Errorf("ann's session is walled from her own %s", path)
			}
		}
	}
	if b := of("bob"); !slices.Contains(b.Hide, paths.AgentsDir(r.l.Home)+"/"+annKey) || !slices.Contains(b.Hide, paths.AccountDir(r.l.Home, "main")) ||
		slices.Contains(b.Hide, paths.AgentsDir(r.l.Home)+"/"+bobKey) {
		t.Errorf("bob's wall: %v", b.Hide)
	}
}

// A person's own folder exists once their session has started on the machine.
func TestASessionMakesItsPersonsOwnFolder(t *testing.T) {
	r := newLaunchRig(t)
	owns(t, r, "p2", "ann")
	if _, err := r.l.Confinement("ann", "", fakeDriver{vendor: "claude"}, nil); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(paths.PersonDir(r.l.Home, "p2")); err != nil || !info.IsDir() {
		t.Fatalf("%v %v", info, err)
	}
}
