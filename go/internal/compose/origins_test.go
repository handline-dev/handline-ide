package compose

import (
	"os/exec"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/storetest"
)

// A workspace made between two of the periodic reads has its remote known on the next pass.
func TestANewWorkspacesRemoteIsReadWithoutWaitingForThePeriod(t *testing.T) {
	p, _ := rig(t)
	sweep := originsSweep("main")
	if err := sweep(p.db, 1000); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "https://example.com/acme/shop.git"}} {
		if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	storetest.Exec(t, p.db, "INSERT INTO workspaces(name, folder, session_mode, created_at, machine) VALUES('shop', ?, 'chat', 1, 'main')", folder)
	if err := sweep(p.db, 1001); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := p.db.QueryRow("SELECT id FROM workspaces WHERE name = 'shop'").Scan(&id); err != nil {
		t.Fatal(err)
	}
	got, err := team.OriginsOf(p.db, id)
	if err != nil || got[folder] != "https://example.com/acme/shop.git" {
		t.Fatalf("origins %v, %v", got, err)
	}
}
