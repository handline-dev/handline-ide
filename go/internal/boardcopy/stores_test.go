package boardcopy

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// Each person's store is copied into that person's own folder, and the id the copy is begun with stays with the store across a restart.
func TestEachPersonStoreIsCopiedInItsPersonsFolder(t *testing.T) {
	home := t.TempDir()
	path := func(person string) string { return filepath.Join(home, "people", person, "store.sqlite") }
	for _, p := range []string{"p1", "p2"} {
		if err := os.MkdirAll(filepath.Dir(path(p)), 0o700); err != nil {
			t.Fatal(err)
		}
		db, err := storetest.OpenAt(t, path(p))
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
	}
	var said int
	var s Stores
	s.Sync(home, []string{"p1", "p2"}, path, func(string, ...any) { said++ })
	if got := s.Held(); len(got) != 2 || !slices.Contains(got, "p1") || !slices.Contains(got, "p2") || said != 0 {
		t.Fatalf("copies of %v, %d lines said", got, said)
	}
	first, err := os.ReadFile(filepath.Join(StoreDir(home, "p1"), marker))
	if err != nil {
		t.Fatalf("p1's copy has no marker in its folder: %v", err)
	}
	if err := s.Stop(); err != nil {
		t.Fatal(err)
	}
	s.Sync(home, []string{"p1"}, path, func(string, ...any) {})
	if len(s.Held()) != 0 {
		t.Fatal("a copy started after Stop")
	}
	var again Stores
	again.Sync(home, []string{"p1"}, path, func(string, ...any) {})
	defer func() { _ = again.Stop() }()
	second, _ := os.ReadFile(filepath.Join(StoreDir(home, "p1"), marker))
	if string(first) != string(second) {
		t.Fatalf("the copy was begun again on a restart: %q then %q", first, second)
	}
}
