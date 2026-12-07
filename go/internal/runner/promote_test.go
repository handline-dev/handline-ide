package runner

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A board set aside in the same second, or only its journal, keeps its name: the next takes a free one.
func TestABoardSetAsideInTheSameSecondKeepsItsName(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(100, 0)
	if got := freeAside(dir, now); got != filepath.Join(dir, "db.set-aside-100.sqlite") {
		t.Fatalf("first: %s", got)
	}
	for _, f := range []string{"db.set-aside-100.sqlite", "db.set-aside-100-1.sqlite-wal"} {
		if err := os.WriteFile(filepath.Join(dir, f), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := freeAside(dir, now); got != filepath.Join(dir, "db.set-aside-100-2.sqlite") {
		t.Fatalf("taken: %s", got)
	}
}
