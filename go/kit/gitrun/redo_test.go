package gitrun

import "testing"

// A later commit of a task that rewrites or deletes lines an earlier commit of the same task added is a redo; one that only adds other
// lines to the same file is not, nor is another task rewriting them, nor anything on main before the range.
func TestRedosAreATasksCommitsRewritingEachOther(t *testing.T) {
	dir := repo(t)
	write(t, dir, "a.go", lines(5, "base"))
	tgit(t, dir, "commit", "-q", "-m", "seed (T1)") // local-ref-ok: a fixture id
	base := tgit(t, dir, "rev-parse", "HEAD")

	write(t, dir, "a.go", lines(5, "base")+"first\nsecond\n")
	write(t, dir, "gone.go", "x\ny\n")
	tgit(t, dir, "commit", "-q", "-m", "add (T1)") // local-ref-ok: a fixture id
	added := tgit(t, dir, "rev-parse", "HEAD")
	write(t, dir, "a.go", "top\n"+lines(5, "base")+"first\nsecond\n")
	tgit(t, dir, "commit", "-q", "-m", "other lines (T1)") // local-ref-ok: a fixture id
	if rs, err := Redos(dir, base, "HEAD"); err != nil || len(rs) != 0 {
		t.Fatalf("other lines of one file: %+v %v", rs, err)
	}
	write(t, dir, "a.go", "top\n"+lines(5, "rewritten")+"first\nSECOND\n")
	tgit(t, dir, "commit", "-q", "-m", "another task (T2)") // local-ref-ok: a fixture id
	if rs, err := Redos(dir, base, "HEAD"); err != nil || len(rs) != 0 {
		t.Fatalf("another task's lines and main's: %+v %v", rs, err)
	}

	write(t, dir, "a.go", "top\n"+lines(5, "rewritten")+"FIRST\nSECOND\n")
	tgit(t, dir, "rm", "-q", "gone.go")
	tgit(t, dir, "commit", "-q", "-m", "redo (T1, T3)") // local-ref-ok: a fixture id
	later := tgit(t, dir, "rev-parse", "HEAD")
	rs, err := Redos(dir, base, "HEAD")
	if err != nil || len(rs) != 2 {
		t.Fatalf("%+v %v", rs, err)
	}
	want := map[string]int{"a.go": 1, "gone.go": 2}
	for _, r := range rs {
		if r.Task != 1 || r.Later != later || r.Earlier != added || want[r.Path] != r.Lines {
			t.Fatalf("%+v", rs)
		}
	}
	if rs[0].Line() != short(later)+" rewrites 1 lines "+short(added)+" added in a.go" {
		t.Fatal(rs[0].Line())
	}
}
