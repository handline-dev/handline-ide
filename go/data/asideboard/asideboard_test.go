package asideboard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/joined"
)

// The board set aside when a newer master outranked this one is the first set aside from then on, not one set aside before.
func TestFindTakesTheBoardSetAsideWhenOutranked(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	home, dir := t.TempDir(), t.TempDir()
	if _, ok := Find(home, dir); ok {
		t.Fatal("found a board with none set aside")
	}
	for _, n := range []string{"db.set-aside-100.sqlite", "db.set-aside-300.sqlite", "db.set-aside-200.sqlite", "db.set-aside-200-1.sqlite", "db.sqlite"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := joined.Step(home, joined.NewerFound, joined.With{SetAside: &joined.SetAside{Since: 150, Master: 3}}); err != nil {
		t.Fatal(err)
	}
	if f, ok := Find(home, dir); !ok || filepath.Base(f) != "db.set-aside-200.sqlite" {
		t.Fatalf("found %q %v", f, ok)
	}
}
