package team

import (
	"path/filepath"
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
