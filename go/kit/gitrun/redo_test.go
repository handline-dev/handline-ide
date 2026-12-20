package gitrun

import (
	"fmt"
	"testing"
)

// taskCommits makes commits each of the tasks it is told, matched as a recorded change is (TasksOfMatched), never by a task in the subject.
type taskCommits struct {
	t        *testing.T
	dir      string
	n        int
	recorded []AuthoredCommit
	tasks    []int64
}

// firstParentOnly asks Commits for the commits on the first-parent line alone.
const firstParentOnly = false

// commit commits what is staged as the commit of tasks, each at its own author date, and is its sha.
func (c *taskCommits) commit(subject string, tasks ...int64) string {
	c.t.Helper()
	c.n++
	tgit(c.t, c.dir, "commit", "-q", "-m", subject, fmt.Sprintf("--date=2026-01-01T10:%02d:00Z", c.n))
	sha := tgit(c.t, c.dir, "rev-parse", "HEAD")
	cs, err := Commits(c.dir, sha+"^", sha, firstParentOnly)
	if err != nil || len(cs) != 1 {
		c.t.Fatalf("%+v %v", cs, err)
	}
	for _, tid := range tasks {
		c.recorded = append(c.recorded, Authored(cs)[0])
		c.tasks = append(c.tasks, tid)
	}
	return sha
}

func (c *taskCommits) tasksOf(commits []AuthoredCommit) (map[string][]int64, error) {
	return TasksOfMatched(c.recorded, c.tasks, commits), nil
}

// A later commit of a task that rewrites or deletes lines an earlier commit of the same task added is a redo; one that only adds other
// lines to the same file is not, nor is another task rewriting them, nor anything on main before the range. Whose a commit is, is the
// task whose recorded change holds it: no subject names one.
func TestRedosAreATasksCommitsRewritingEachOther(t *testing.T) {
	dir := repo(t)
	c := &taskCommits{t: t, dir: dir}
	write(t, dir, "a.go", lines(5, "base"))
	base := c.commit("seed", 1)

	write(t, dir, "a.go", lines(5, "base")+"first\nsecond\n")
	write(t, dir, "gone.go", "x\ny\n")
	added := c.commit("add", 1)
	write(t, dir, "a.go", "top\n"+lines(5, "base")+"first\nsecond\n")
	c.commit("other lines", 1)
	if rs, err := Redos(dir, base, "HEAD", c.tasksOf); err != nil || len(rs) != 0 {
		t.Fatalf("other lines of one file: %+v %v", rs, err)
	}
	write(t, dir, "a.go", "top\n"+lines(5, "rewritten")+"first\nSECOND\n")
	c.commit("another task", 2)
	if rs, err := Redos(dir, base, "HEAD", c.tasksOf); err != nil || len(rs) != 0 {
		t.Fatalf("another task's lines and main's: %+v %v", rs, err)
	}

	write(t, dir, "a.go", "top\n"+lines(5, "rewritten")+"FIRST\nSECOND\n")
	tgit(t, dir, "rm", "-q", "gone.go")
	later := c.commit("redo", 1, 3)
	rs, err := Redos(dir, base, "HEAD", c.tasksOf)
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
	// a task's commits rebased (new shas, the same author keys) are still its own
	tgit(t, dir, "checkout", "-q", "-b", "moved", base)
	write(t, dir, "other.go", "o\n")
	tgit(t, dir, "commit", "-q", "-m", "main moved", "--date=2026-01-01T11:00:00Z")
	moved := tgit(t, dir, "rev-parse", "HEAD")
	tgit(t, dir, "checkout", "-q", "main")
	tgit(t, dir, "rebase", "-q", moved)
	if rs, err := Redos(dir, moved, "HEAD", c.tasksOf); err != nil || len(rs) != 2 || rs[0].Later == later {
		t.Fatalf("rebased: %+v %v", rs, err)
	}
}
