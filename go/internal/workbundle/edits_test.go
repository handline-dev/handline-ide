package workbundle

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/kit/gitrun"
)

func TestCaptureEditsLeavesSourceUntouchedAndSkipsExcludedPaths(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string { return testgit.Run(t, dir, args...) }
	git("init", "-q", "-b", "main")
	for _, name := range []string{"changed", "removed", "renamed", "executable"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("before\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.key"), []byte("old placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	git("add", "-A")
	git("commit", "-qm", "base")
	head := git("rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(dir, "changed"), []byte("after\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, "removed")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(dir, "renamed"), filepath.Join(dir, "new-name")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("changed", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.key"), []byte("new tracked placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	makeLargeEdit(t, dir, "large")
	makeLargeEdit(t, dir, "staged-large")
	git("add", "staged-large")
	before := git("status", "--porcelain", "-z", "--untracked-files=all")
	index, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := CaptureEdits(context.Background(), dir, head, 1, 0)
	if err != nil || snapshot.SHA == "" || !slices.Contains(snapshot.Skipped, ".env") || !slices.Contains(snapshot.Skipped, "tracked.key") || !slices.Contains(snapshot.Skipped, "large") || !slices.Contains(snapshot.Skipped, "staged-large") {
		t.Fatalf("snapshot %+v: %v", snapshot, err)
	}
	for _, name := range []string{".env", "tracked.key"} {
		sha := git("hash-object", name)
		if gitrun.Run(dir, "cat-file", "-e", sha).RC == 0 {
			t.Fatalf("new secret content was written for %s", name)
		}
	}
	for _, name := range []string{"changed", "new-name", "executable", "link"} {
		if gitrun.Run(dir, "cat-file", "-e", snapshot.SHA+":"+name).RC != 0 {
			t.Fatalf("%s missing from the snapshot", name)
		}
	}
	for _, name := range []string{"removed", "renamed", ".env", "large", "staged-large"} {
		if gitrun.Run(dir, "cat-file", "-e", snapshot.SHA+":"+name).RC == 0 {
			t.Fatalf("%s unexpectedly in the snapshot", name)
		}
	}
	after, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil || string(index) != string(after) || before != git("status", "--porcelain", "-z", "--untracked-files=all") || git("rev-parse", "HEAD") != head {
		t.Fatal("the source index, status or HEAD changed")
	}
}

func makeLargeEdit(t *testing.T, dir, name string) {
	t.Helper()
	file, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(MaxUntrackedEdit + 1); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestCaptureEditsDoesNotSnapshotAnOperationOrTheWrongHead(t *testing.T) {
	dir := t.TempDir()
	testgit.Run(t, dir, "init", "-q", "-b", "main")
	testgit.Run(t, dir, "commit", "-q", "--allow-empty", "-m", "base")
	head := testgit.Run(t, dir, "rev-parse", "HEAD")
	if got, err := CaptureEdits(context.Background(), dir, head, 1, 0); err != nil || got.SHA != "" {
		t.Fatalf("clean: %+v %v", got, err)
	}
	if _, err := CaptureEdits(context.Background(), dir, strings.Repeat("a", 40), 1, 0); err == nil {
		t.Fatal("accepted a different copied head")
	}
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		path := filepath.Join(dir, ".git", name)
		if err := os.WriteFile(path, []byte("operation"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := CaptureEdits(context.Background(), dir, head, 1, 0); err == nil {
			t.Fatalf("accepted %s", name)
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}
