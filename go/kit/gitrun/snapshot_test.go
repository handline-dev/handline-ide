package gitrun

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestScratchCommitTakesOnlyItsPathsWithoutChangingSource(t *testing.T) {
	dir := repo(t)
	for _, name := range []string{"take", "skip"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	before := Run(dir, "status", "--porcelain").Stdout
	index, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	head := tgit(t, dir, "rev-parse", "HEAD")
	sha, err := ScratchCommit(context.Background(), dir, head, "Save edits", []string{"take"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if Run(dir, "cat-file", "-e", sha+":take").RC != 0 || Run(dir, "cat-file", "-e", sha+":skip").RC == 0 {
		t.Fatal("snapshot did not respect its paths")
	}
	after, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if before != Run(dir, "status", "--porcelain").Stdout || string(index) != string(after) || head != tgit(t, dir, "rev-parse", "HEAD") {
		t.Fatal("snapshot changed the source")
	}
}
