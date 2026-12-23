package projectdir

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func commit(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", name)
	git(t, dir, "commit", "-q", "-m", name)
}

// A branch counts when its tip is on no ref of origin: one only here, one ahead of its counterpart; a pushed one and one behind do not.
func TestUnpushedCountsBranchesOnlyHere(t *testing.T) {
	root := t.TempDir()
	bare, work := filepath.Join(root, "o.git"), filepath.Join(root, "work")
	git(t, root, "init", "-q", "--bare", "-b", "main", bare)
	git(t, root, "clone", "-q", bare, work)
	commit(t, work, "a")
	git(t, work, "branch", "-M", "main")
	git(t, work, "push", "-q", "origin", "main")
	git(t, work, "branch", "pushed")
	git(t, work, "push", "-q", "origin", "pushed")
	git(t, work, "branch", "ahead")
	git(t, work, "push", "-q", "origin", "ahead")
	git(t, work, "branch", "same-tip-no-counterpart")
	git(t, work, "checkout", "-q", "-b", "local-only")
	commit(t, work, "c")
	git(t, work, "checkout", "-q", "ahead")
	commit(t, work, "b")
	git(t, work, "checkout", "-q", "main")
	git(t, work, "branch", "behind", "HEAD")
	git(t, work, "push", "-q", "origin", "main:behind")
	got, read := Unpushed(context.Background(), work)
	if !read || got != 2 {
		t.Fatalf("only here %d (read %v), want local-only and ahead, not a branch whose commits origin holds", got, read)
	}
}

func TestUnpushedWithNothingFetchedCountsEveryBranchAndNoRepoCountsNone(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q", "-b", "main", root)
	commit(t, root, "a")
	git(t, root, "branch", "other")
	if got, read := Unpushed(context.Background(), root); !read || got != 2 {
		t.Fatalf("no origin: %d %v", got, read)
	}
	if got, read := Unpushed(context.Background(), t.TempDir()); !read || got != 0 {
		t.Fatalf("not a repo: %d %v", got, read)
	}
	if _, read := Unpushed(context.Background(), filepath.Join(t.TempDir(), "gone")); read {
		t.Fatal("a folder that is gone was read")
	}
	if got := UnpushedOf([]string{root}); got[root] != 2 {
		t.Fatalf("by folder %v", got)
	}
}
