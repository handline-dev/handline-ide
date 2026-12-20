package gitrun

import (
	"path/filepath"
	"slices"
	"testing"
)

// A done after the agent pushed its own work to main finds that work by the push: what origin's copy of main was before the push that
// brought the commit. A commit that came by a fetch is not the clone's own push.
func TestPushedBeforeIsMainBeforeTheClonesOwnPush(t *testing.T) {
	bare, work := remote(t, "main")
	tgit(t, work, "commit", "-q", "--allow-empty", "-m", "first")
	first := tgit(t, work, "rev-parse", "HEAD")
	tgit(t, work, "push", "-q", "origin", "HEAD:main")
	if got := PushedBefore(work, first); got != "" {
		t.Fatalf("the first push of a clone keeps no value before it: %q", got)
	}
	before := tgit(t, work, "rev-parse", "origin/main")
	write(t, work, "a.txt", "a\n")
	tgit(t, work, "commit", "-q", "-m", "a")
	write(t, work, "b.txt", "b\n")
	tgit(t, work, "commit", "-q", "-m", "b")
	pushed := tgit(t, work, "rev-parse", "HEAD")
	tgit(t, work, "push", "-q", "origin", "HEAD:main")
	if got := PushedBefore(work, pushed); got != before {
		t.Fatalf("the push's base: %q, want %s", got, before)
	}
	if cs, err := Between(work, before, pushed); err != nil || len(cs) != 2 || cs[0].Subject != "a" || cs[1].Subject != "b" {
		t.Fatalf("what the push added: %+v %v", cs, err)
	}

	other := filepath.Join(t.TempDir(), "other")
	tgit(t, filepath.Dir(other), "clone", "-q", bare, other)
	write(t, other, "c.txt", "c\n")
	tgit(t, other, "commit", "-q", "-m", "c")
	tgit(t, other, "push", "-q", "origin", "HEAD:main")
	fetched := tgit(t, other, "rev-parse", "HEAD")
	tgit(t, work, "fetch", "-q")
	if got := PushedBefore(work, fetched); got != "" {
		t.Fatalf("a commit fetched is no push of this clone's: %q", got)
	}
	if got := PushedBefore(work, pushed); got != before {
		t.Fatalf("the push's base after a fetch: %q, want %s", got, before)
	}
}

// The files of each task are those of its recorded commits that landed, found by their author keys after a rebase gave them new shas.
func TestFilesOfTasksAreThoseOfTheirLandedCommits(t *testing.T) {
	dir := repo(t)
	tgit(t, dir, "checkout", "-q", "-b", "work")
	write(t, dir, "a/one.txt", "1\n")
	tgit(t, dir, "commit", "-q", "-m", "one", "--date=2026-01-01T10:00:00Z")
	one := keyOf(t, dir)
	write(t, dir, "b/two.txt", "2\n")
	tgit(t, dir, "commit", "-q", "-m", "two", "--date=2026-01-01T10:01:00Z")
	two := keyOf(t, dir)
	write(t, dir, "c/three.txt", "3\n")
	tgit(t, dir, "commit", "-q", "-m", "three", "--date=2026-01-01T10:02:00Z")
	three := keyOf(t, dir)
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	tgit(t, dir, "rebase", "-q", "main", "work")
	tgit(t, dir, "reset", "-q", "--hard", "work~1") // the third has not landed
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "merge", "-q", "--ff-only", "work")
	files, err := FilesOfTasks(dir, map[int64][]AuthorKey{1: {one, two}, 2: {three}})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files[1])
	if len(files) != 1 || !slices.Equal(files[1], []string{"a/one.txt", "b/two.txt"}) {
		t.Fatalf("%v", files)
	}
}
