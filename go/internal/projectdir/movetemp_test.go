package projectdir

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestAMoveTempFolderNamesItsProcess(t *testing.T) {
	name := tempName(".shop", stagedMark)
	if want := ".shop.moving-" + strconv.Itoa(os.Getpid()) + "-"; name != want {
		t.Fatalf("%q, want %q", name, want)
	}
	for _, c := range []struct {
		name, mark string
		pid        int
	}{
		{".shop.moving-123-4567", stagedMark, 123},
		{".shop.clone-77-1", cloneMark, 77},
		{"handline-move-9-55", bundleMark, 9},
		{".shop.moving-4567", stagedMark, 0}, // made before the pid was written in
		{".shop.moving-x-1", stagedMark, 0},
		{"shop", stagedMark, 0},
	} {
		if got := tempOwner(c.name, c.mark); got != c.pid {
			t.Errorf("%s: %d, want %d", c.name, got, c.pid)
		}
	}
}

// reap is served as an op: it takes the folders of dead processes beside the dirs it is given, and none that are young.
func TestReapIsServedAsAnOpAndTakesOnlyWhatNoLiveProcessMade(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir := t.TempDir()
	old := time.Now().Add(-time.Hour)
	for name, at := range map[string]time.Time{".a.moving-2147483646-1": old, ".b.clone-2147483646-1": time.Now(), ".c.moving-" + strconv.Itoa(os.Getpid()) + "-1": old} {
		p := filepath.Join(dir, name)
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Serve("reap", WithMachine(map[string]any{"dirs": []any{"relative/dir"}}, "x")); err == nil {
		t.Fatal("a relative folder was taken")
	}
	got, err := Serve("reap", WithMachine(map[string]any{"dirs": []any{dir}}, "x"))
	if err != nil {
		t.Fatal(err)
	}
	if removed, _ := got["removed"].([]string); len(removed) != 1 || removed[0] != filepath.Join(dir, ".a.moving-2147483646-1") {
		t.Fatalf("removed %v", got["removed"])
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 2 {
		t.Fatalf("left %v", entries)
	}
}
