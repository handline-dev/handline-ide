package projectdir

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func refusalOf(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var r *Refusal
	if !errors.As(err, &r) {
		t.Fatalf("not a refusal: %v", err)
	}
	return r.Why
}

func TestAMoveFitsWhereItsPathsAreFreeAndCanBeMadeAndThereIsRoom(t *testing.T) {
	root := t.TempDir()
	m := Manifest{Folders: []string{filepath.Join(root, "new", "shop")}, Worktrees: []Worktree{{Path: filepath.Join(root, "new", "shop.worktrees.noindex", "bob-1"), Of: filepath.Join(root, "new", "shop")}}}
	if err := fit(m, 1<<20, "Air"); err != nil {
		t.Fatal(err)
	}
}

func TestAMoveDoesNotFitOnAPathThatIsThereAlready(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "shop"), 0o755); err != nil {
		t.Fatal(err)
	}
	why := refusalOf(t, fit(Manifest{Folders: []string{filepath.Join(root, "shop")}}, 0, "Air"))
	if !strings.Contains(why, "is there already on Air") {
		t.Fatalf("%q", why)
	}
}

func TestAMoveDoesNotFitUnderAFolderThisMachineCannotWriteIn(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes everywhere")
	}
	root := t.TempDir()
	home := filepath.Join(root, "other-user")
	if err := os.Mkdir(home, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(home, 0o700) })
	why := refusalOf(t, fit(Manifest{Folders: []string{filepath.Join(home, "work", "shop")}}, 0, "Air"))
	if !strings.Contains(why, "cannot be made on Air") || !strings.Contains(why, "is not writable there") || !strings.Contains(why, "another user's home folder") {
		t.Fatalf("%q", why)
	}
}

func TestAMoveDoesNotFitOnADiskWithLessRoomThanItMayTake(t *testing.T) {
	m := Manifest{Folders: []string{filepath.Join(t.TempDir(), "shop")}}
	why := refusalOf(t, fit(m, 1<<60, "Air"))
	if !strings.Contains(why, "Air has") || !strings.Contains(why, "free some room first") {
		t.Fatalf("%q", why)
	}
}

func TestAMoveDoesNotFitWhereAFolderIsNotAFolder(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	why := refusalOf(t, fit(Manifest{Folders: []string{filepath.Join(root, "file", "shop")}}, 0, "Air"))
	if !strings.Contains(why, "cannot be made on Air") {
		t.Fatalf("%q", why)
	}
}

// The plan the source answers to a preflight says how many bytes a whole send would take, and the target's fit takes that manifest as it is.
func TestAPreflightPlansOnTheSourceAndAsksTheTargetToFitIt(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a.txt"), make([]byte, 5000), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Serve("plan", map[string]any{"machine": "Mini", "folders": []string{src}, "bytes": true})
	if err != nil {
		t.Fatal(err)
	}
	if size, _ := got["bytes"].(int64); size < 5000 {
		t.Fatalf("bytes %v", got["bytes"])
	}
	if _, err := Serve("fit", map[string]any{"machine": "Air", "manifest": got["manifest"], "bytes": got["bytes"]}); err == nil ||
		!strings.Contains(err.Error(), "is there already on Air") {
		t.Fatalf("the same path on the same disk is taken: %v", err)
	}
}
