package github

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckedAccountDoesNotReplaceANewerFolder(t *testing.T) {
	home := t.TempDir()
	keep := func(who Who) {
		t.Helper()
		dir, err := Pending(home, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Keep(home, "p1", dir, who); err != nil {
			t.Fatal(err)
		}
	}
	who := Who{ID: 1, Login: "first"}
	keep(who)
	snapshot, ok, err := SnapshotOf(home, "p1")
	if err != nil || !ok {
		t.Fatalf("snapshot: %v %v", ok, err)
	}
	keep(who) // a legacy connection can have the same empty id and public account
	changed := Who{ID: 1, Login: "changed"}
	if _, applied, err := ApplyChecked(home, "p1", snapshot, &changed); err != nil || applied {
		t.Fatalf("stale answer: %v %v", applied, err)
	}
	if current, _ := Connected(home, "p1"); current.Login != "first" {
		t.Fatalf("new connection changed: %+v", current)
	}
	snapshot, _, _ = SnapshotOf(home, "p1")
	if _, applied, err := ApplyChecked(home, "p1", snapshot, &changed); err != nil || !applied {
		t.Fatalf("current answer: %v %v", applied, err)
	}
	if current, _ := Connected(home, "p1"); current.Login != "changed" {
		t.Fatalf("account not refreshed: %+v", current)
	}
}
