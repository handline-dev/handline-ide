package gitrun

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	tgit(t, dir, "add", name)
}

func lines(n int, word string) string {
	return strings.Repeat(word+"\n", n)
}

// A task's change is read from the newest branch holding its commits, against its merge base: each file's status and lines, and an id a
// clean rebase keeps. A later version of the work is what it changes over the earlier one.
func TestATasksChangeIsItsBranchOverItsMergeBase(t *testing.T) {
	dir := repo(t)
	write(t, dir, "apps/a.tsx", lines(10, "a"))
	write(t, dir, "apps/gone.tsx", "x\n")
	write(t, dir, "go/main.go", lines(5, "m"))
	tgit(t, dir, "commit", "-q", "-m", "seed")
	if c, err := TaskChange(dir, 7); err != nil || c.ID != "" {
		t.Fatalf("no commit names the task: %+v %v", c, err)
	}
	tgit(t, dir, "checkout", "-q", "-b", "work")
	tgit(t, dir, "commit", "-q", "--allow-empty", "-m", "other (T70)") // local-ref-ok: a fixture id
	write(t, dir, "apps/a.tsx", lines(9, "a")+"b\n")
	write(t, dir, "apps/new.tsx", "n\n")
	tgit(t, dir, "rm", "-q", "apps/gone.tsx")
	tgit(t, dir, "commit", "-q", "-m", "part (T7)")
	c, err := TaskChange(dir, 7)
	if err != nil || c.ID == "" || c.Tip != tgit(t, dir, "rev-parse", "work") || c.Branch != "work" {
		t.Fatalf("%+v %v", c, err)
	}
	got := map[string]ChangedFile{}
	for _, f := range c.Files {
		got[f.Path] = f
	}
	if a := got["apps/a.tsx"]; a.Status != 'M' || a.Lines() != 2 || got["apps/new.tsx"].Status != 'A' || got["apps/gone.tsx"].Status != 'D' || len(got) != 3 {
		t.Fatalf("%+v", c.Files)
	}

	// main moves on elsewhere; the rebase moves no line of the work, so its id stays.
	tgit(t, dir, "checkout", "-q", "main")
	write(t, dir, "go/main.go", lines(6, "m"))
	tgit(t, dir, "commit", "-q", "-m", "elsewhere")
	tgit(t, dir, "checkout", "-q", "work")
	tgit(t, dir, "rebase", "-q", "main")
	again, err := TaskChange(dir, 7)
	if err != nil || again.ID != c.ID || again.Tip == c.Tip || len(again.Since(c)) != 0 || !again.RebaseOf(dir, c) {
		t.Fatalf("a clean rebase: %+v %v, since %+v", again, err, again.Since(c))
	}

	// A review fix of one line is a two-line edit over the first version; dropping the new file puts it back as a delete.
	write(t, dir, "apps/a.tsx", lines(8, "a")+"c\nb\n")
	tgit(t, dir, "rm", "-q", "apps/new.tsx")
	tgit(t, dir, "commit", "-q", "-m", "fix (T7)")
	fixed, err := TaskChange(dir, 7)
	if err != nil || fixed.ID == c.ID {
		t.Fatalf("%+v %v", fixed, err)
	}
	delta := map[string]ChangedFile{}
	for _, f := range fixed.Since(c) {
		delta[f.Path] = f
	}
	if a := delta["apps/a.tsx"]; a.Status != 'M' || a.Lines() != 2 || delta["apps/new.tsx"].Status != 'D' || len(delta) != 2 {
		t.Fatalf("%+v", delta)
	}
	if fixed.RebaseOf(dir, c) {
		t.Fatal("a fix keeps the first version")
	}
	if old, err := ChangeAt(dir, c.Tip); err != nil || old.ID != c.ID {
		t.Fatalf("the first version read again: %+v %v", old, err)
	}
}

// A later task's branch stacked on a task's own holds its commits too and is newer, but its change is not the task's: the task's change
// is its own branch with an unnamed fix on top, else its newest commit; the stacked task's change is still its whole branch.
func TestATasksChangeSkipsAnotherTasksBranchStackedOnIt(t *testing.T) {
	dir := repo(t)
	write(t, dir, "seed.txt", "s\n")
	tgit(t, dir, "commit", "-q", "-m", "seed")
	at := func(minute int) { t.Setenv("GIT_COMMITTER_DATE", fmt.Sprintf("2026-01-01T10:%02d:00Z", minute)) }
	tgit(t, dir, "checkout", "-q", "-b", "own")
	at(1)
	write(t, dir, "a.txt", "a\n")
	tgit(t, dir, "commit", "-q", "-m", "a (T7)")
	named := tgit(t, dir, "rev-parse", "HEAD")
	at(2)
	write(t, dir, "a.txt", "a2\n")
	tgit(t, dir, "commit", "-q", "-m", "review fix")
	tgit(t, dir, "checkout", "-q", "-b", "stacked")
	at(3)
	write(t, dir, "b.txt", "b\n")
	tgit(t, dir, "commit", "-q", "-m", "b (T8)")

	paths := func(c Change) string {
		var out []string
		for _, f := range c.Files {
			out = append(out, f.Path)
		}
		return strings.Join(out, " ")
	}
	if c, err := TaskChange(dir, 7); err != nil || c.Branch != "own" || c.Tip != tgit(t, dir, "rev-parse", "own") || paths(c) != "a.txt" {
		t.Fatalf("the task's own branch: %+v %v", c, err)
	}
	if c, err := TaskChange(dir, 8); err != nil || c.Branch != "stacked" || paths(c) != "a.txt b.txt" {
		t.Fatalf("the stacked task: %+v %v", c, err)
	}
	tgit(t, dir, "branch", "-q", "-D", "own")
	if c, err := TaskChange(dir, 8); err != nil || c.Branch != "stacked" || paths(c) != "a.txt b.txt" {
		t.Fatalf("the stacked task alone: %+v %v", c, err)
	}
	if c, err := TaskChange(dir, 7); err != nil || c.Branch != "" || c.Tip != named || paths(c) != "a.txt" {
		t.Fatalf("no own branch left: %+v %v", c, err)
	}
}

func TestHeaderPathTakesThePathOnce(t *testing.T) {
	for in, want := range map[string]string{"a/x.go b/x.go": "x.go", "a/d e/f g b/d e/f g": "d e/f g"} {
		if got := headerPath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// RebaseOf holds through a rebase beside a hunk, which gives a new id, and not when the work moves one of its own lines.
func TestRebaseOfHoldsBesideAHunkNotForAMovedLine(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.txt", lines(3, "a")+"b\n"+lines(3, "c"))
	tgit(t, dir, "commit", "-q", "-m", "seed")
	tgit(t, dir, "checkout", "-q", "-b", "work")
	write(t, dir, "a.txt", lines(3, "a")+"x\ny\n"+lines(3, "c"))
	tgit(t, dir, "commit", "-q", "-m", "part (T7)")
	c, err := TaskChange(dir, 7)
	if err != nil {
		t.Fatal(err)
	}
	tgit(t, dir, "checkout", "-q", "main")
	write(t, dir, "a.txt", "z\n"+lines(2, "a")+"b\n"+lines(3, "c"))
	tgit(t, dir, "commit", "-q", "-m", "beside")
	tgit(t, dir, "checkout", "-q", "work")
	tgit(t, dir, "rebase", "-q", "main")
	again, err := TaskChange(dir, 7)
	if err != nil || again.ID == c.ID || !again.RebaseOf(dir, c) {
		t.Fatalf("a rebase beside the hunk: %+v %v", again, err)
	}
	write(t, dir, "a.txt", "z\n"+lines(2, "a")+"y\nx\n"+lines(3, "c"))
	tgit(t, dir, "commit", "-q", "-m", "swap (T7)")
	swapped, err := TaskChange(dir, 7)
	if err != nil || len(swapped.Since(c)) != 0 || swapped.RebaseOf(dir, c) {
		t.Fatalf("its own lines swapped: %+v %v", swapped, err)
	}
}

// KeepsBesides, case by case: the OK'd change, the rebased one and main's change between their bases, each file by its + and - lines.
func TestKeepsBesidesTakesOnlyMainsLines(t *testing.T) {
	ch := func(files ...ChangedFile) Change { return Change{ID: "id", Files: files} }
	f := func(path string, lines ...string) ChangedFile {
		return ChangedFile{Path: path, Status: 'M', lines: lines}
	}
	for _, c := range []struct {
		name           string
		old, now, main Change
		want           bool
	}{
		{"own line kept over main's", ch(f("a", "-a", "+c")), ch(f("a", "-b", "+c")), ch(f("a", "-a", "+b")), true},
		{"main's line brought in", ch(f("a", "+c")), ch(f("a", "+c", "+b")), ch(f("x", "+b")), true},
		{"a new line merging both sides", ch(f("a", "-a", "+c")), ch(f("a", "-b", "+cb")), ch(f("a", "-a", "+b")), false},
		{"an own line dropped", ch(f("a", "+c", "+d")), ch(f("a", "+c")), ch(f("a", "-a", "+b")), false},
		{"a moved block carrying main's edit", ch(f("a", "-x"), f("b", "+x")), ch(f("a", "-y"), f("b", "+y")), ch(f("a", "-x", "+y")), true},
		{"main's line used twice by one sign", ch(f("a", "+c")), ch(f("a", "+c", "+b", "+b")), ch(f("a", "+b")), false},
		{"a file of its own gone", ch(f("a", "+c"), f("n", "+n")), ch(f("a", "+c")), ch(f("a", "-a", "+b")), false},
		{"a binary file that differs", ch(ChangedFile{Path: "p", Status: 'M', Binary: true, blob: "1"}), ch(ChangedFile{Path: "p", Status: 'M', Binary: true, blob: "2"}), ch(), false},
		{"nothing differs", ch(f("a", "+c")), ch(f("a", "+c")), ch(), true},
		{"its own lines reordered", ch(f("a", "+if x {", "+}", "+del()")), ch(f("a", "+if x {", "+del()", "+}")), ch(f("z", "+q")), false},
		{"a line main removed put back", ch(f("a", "+c")), ch(f("a", "+c", "+guard()")), ch(f("x", "-guard()")), false},
		{"a brace from another file", ch(f("a", "+c")), ch(f("a", "+c", "+}")), ch(f("pnpm-lock.yaml", "+}")), false},
		{"a brace main added in the same file", ch(f("a", "+c")), ch(f("a", "+c", "+}")), ch(f("a", "+}")), true},
		{"a new empty file", ch(f("a", "+c")), ch(f("a", "+c"), ChangedFile{Path: "run.sh", Status: 'A'}), ch(f("a", "+b")), false},
	} {
		if got := c.now.KeepsBesides(c.old, c.main); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// What of a task's work reached the remote is read from a fresh clone: the remote branch holding its newest commit, and none for work
// that never left the machine it was made on; work that landed is on the default branch.
func TestPushedIsTheRemoteBranchHoldingTheTasksWork(t *testing.T) {
	bare, work := remote(t, "main")
	tgit(t, work, "checkout", "-q", "-b", "air-work")
	tgit(t, work, "commit", "-q", "--allow-empty", "-m", "part (T7)") // local-ref-ok: a fixture id
	tgit(t, work, "push", "-q", "origin", "air-work")
	tgit(t, work, "commit", "-q", "--allow-empty", "-m", "kept here (T8)") // local-ref-ok: a fixture id
	head := tgit(t, work, "rev-parse", "air-work~1")
	fresh := filepath.Join(t.TempDir(), "fresh")
	tgit(t, filepath.Dir(fresh), "clone", "-q", bare, fresh)
	if branch, sha, err := Pushed(fresh, 7); err != nil || branch != "air-work" || sha != head {
		t.Fatalf("pushed work: %q %q %v, want air-work %s", branch, sha, err, head)
	}
	if branch, sha, err := Pushed(fresh, 8); err != nil || branch != "" || sha != "" {
		t.Fatalf("work never pushed: %q %q %v", branch, sha, err)
	}
	tgit(t, work, "checkout", "-q", "main")
	tgit(t, work, "commit", "-q", "--allow-empty", "-m", "landed (T9)") // local-ref-ok: a fixture id
	tgit(t, work, "push", "-q", "origin", "main")
	landed := tgit(t, work, "rev-parse", "main")
	tgit(t, fresh, "fetch", "-q")
	if branch, sha, err := Pushed(fresh, 9); err != nil || branch != "main" || sha != landed {
		t.Fatalf("work that landed: %q %q %v, want main %s", branch, sha, err, landed)
	}
}
