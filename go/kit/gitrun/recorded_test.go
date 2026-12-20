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

// The files of each task are those of its recorded commits that landed, found by their author keys and subjects after a rebase gave them
// new shas.
func TestFilesOfTasksAreThoseOfTheirLandedCommits(t *testing.T) {
	dir := repo(t)
	tgit(t, dir, "checkout", "-q", "-b", "work")
	write(t, dir, "a/one.txt", "1\n")
	tgit(t, dir, "commit", "-q", "-m", "one", "--date=2026-01-01T10:00:00Z")
	one := commitOf(t, dir)
	write(t, dir, "b/two.txt", "2\n")
	tgit(t, dir, "commit", "-q", "-m", "two", "--date=2026-01-01T10:01:00Z")
	two := commitOf(t, dir)
	write(t, dir, "c/three.txt", "3\n")
	tgit(t, dir, "commit", "-q", "-m", "three", "--date=2026-01-01T10:02:00Z")
	three := commitOf(t, dir)
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "commit", "-q", "--allow-empty", "-m", "elsewhere")
	tgit(t, dir, "rebase", "-q", "main", "work")
	tgit(t, dir, "reset", "-q", "--hard", "work~1") // the third has not landed
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "merge", "-q", "--ff-only", "work")
	files, err := FilesOfTasks(dir, map[int64][]AuthoredCommit{1: {one, two}, 2: {three}})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(files[1])
	if len(files) != 1 || !slices.Equal(files[1], []string{"a/one.txt", "b/two.txt"}) {
		t.Fatalf("%v", files)
	}
}

// Commits of two tasks made in the same second share their author key, as every agent of a clone commits under its one email: each task
// finds its own alone, by its sha while that is reachable and by its subject once a rebase gave it a new one.
func TestCommitsSharingAnAuthorKeyAreEachTheirOwnTasks(t *testing.T) {
	dir := repo(t)
	tgit(t, dir, "checkout", "-q", "-b", "first")
	write(t, dir, "a/one.txt", "1\n")
	tgit(t, dir, "commit", "-q", "-m", "one", "--date=2026-01-01T10:00:00Z")
	one := commitOf(t, dir)
	tgit(t, dir, "checkout", "-q", "-b", "second", "main")
	write(t, dir, "b/two.txt", "2\n")
	tgit(t, dir, "commit", "-q", "-m", "two", "--date=2026-01-01T10:00:00Z")
	two := commitOf(t, dir)
	if one.Key != two.Key {
		t.Fatalf("the same key: %+v %+v", one, two)
	}
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "merge", "-q", "--ff-only", "first")
	tgit(t, dir, "rebase", "-q", "main", "second") // a new sha for two
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "merge", "-q", "--ff-only", "second")
	files, err := FilesOfTasks(dir, map[int64][]AuthoredCommit{1: {one}, 2: {two}})
	if err != nil || !slices.Equal(files[1], []string{"a/one.txt"}) || !slices.Equal(files[2], []string{"b/two.txt"}) {
		t.Fatalf("%v %v", files, err)
	}
	for _, c := range []struct {
		rec  AuthoredCommit
		want string
	}{{one, one.SHA}, {two, tgit(t, dir, "rev-parse", "main")}} {
		if found, err := Find(dir, []AuthoredCommit{c.rec}, "main"); err != nil || len(found) != 1 || found[0].SHA != c.want {
			t.Fatalf("%s: %+v %v", c.rec.Subject, found, err)
		}
	}
}
