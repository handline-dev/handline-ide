package team

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// A machine is set on the one workspace the move was for: a workspace deleted meanwhile is an error, not a move that did nothing.
func TestSetWorkspaceMachineNeedsTheWorkspaceToBeThere(t *testing.T) {
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if _, err := d.Exec("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'm0')"); err != nil {
		t.Fatal(err)
	}
	if err := SetWorkspaceMachine(d, 1, "r1"); err != nil {
		t.Fatal(err)
	}
	var machine string
	if err := d.QueryRow("SELECT machine FROM workspaces WHERE id = 1").Scan(&machine); err != nil || machine != "r1" {
		t.Fatalf("%q %v", machine, err)
	}
	if err := SetWorkspaceMachine(d, 2, "r1"); err == nil || !strings.Contains(err.Error(), "workspace 2 is gone") {
		t.Fatalf("%v", err)
	}
}

// A workspace of a machine that is gone is the main computer's: its folders are read there.
func TestForgetMachineGivesItsWorkspacesToTheMainComputer(t *testing.T) {
	d := boardOf(t, t.TempDir())
	run(t, d, `INSERT INTO workspaces(id, name, folder, machine, origins, unpushed, created_at) VALUES
		(1, 'shop', '/w/shop', 'r1', '{"/w/shop":"git@h:o/shop.git"}', '{"/w/shop":3}', 0), (2, 'blog', '/w/blog', 'r2', '{}', '{}', 0)`)
	if err := ForgetMachine(d, "r1", "m0"); err != nil {
		t.Fatal(err)
	}
	if folders, err := FoldersOn(d, "m0"); err != nil || !slices.Equal(folders, []string{"/w/shop"}) {
		t.Fatalf("read by the main computer: %v %v", folders, err)
	}
	if got, err := UnpushedOf(d, 1); err != nil || len(got) != 0 {
		t.Fatalf("branches only on the gone machine: %v %v", got, err)
	}
	if got, err := OriginsOf(d, 1); err != nil || got["/w/shop"] != "git@h:o/shop.git" {
		t.Fatalf("origin kept to clone from: %v %v", got, err)
	}
	if machine, _, err := WorkspaceMachine(d, 2); err != nil || machine != "r2" {
		t.Fatalf("another machine's workspace: %q %v", machine, err)
	}
}
