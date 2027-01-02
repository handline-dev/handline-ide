package taskwrites

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// worktree records e.repo as the worker's worktree, as a launch does.
func (e *screenEnv) worktree() {
	e.t.Helper()
	execArgs(e.t, e.d, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 1, ?)", e.worker, "r1::"+e.repo)
}

// plainTask opens task id for the worker and checks out branch from base, with no task number in either.
func (e *screenEnv) plainTask(id int, branch, base string) {
	e.t.Helper()
	execArgs(e.t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(?, 'part', ?, 'gp', 1)", id, e.worker)
	e.git("checkout", "-q", "-b", branch, base)
}

// A branch stacked on another task's recorded one is its own commits alone: the change is read from the newest of the task below.
func TestAStackedBranchLeavesOutTheTaskBelow(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "worker-lower", "main")
	e.edit("go/a.go", 0, 1, "lower")
	e.git("commit", "-q", "-m", "lower")
	lower := e.git("rev-parse", "HEAD")
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, "T1 handed to") {
		t.Fatalf("%q", got)
	}
	e.plainTask(2, "worker-upper", "worker-lower")
	e.edit("go/a.go", 3, 4, "upper")
	e.git("commit", "-q", "-m", "upper")
	upper := e.git("rev-parse", "HEAD")
	if got := e.finish(2, noRecord); !strings.HasPrefix(got, "T2 handed to") {
		t.Fatalf("%q", got)
	}
	ch, err := db.TaskChangeOf(e.d, 2)
	if err != nil || ch == nil || ch.Base != lower || ch.Tip != upper || len(ch.Commits) != 1 || ch.Commits[0].SHA != upper {
		t.Fatalf("the stacked task's change: %+v %v", ch, err)
	}
	if ch, err := db.TaskChangeOf(e.d, 1); err != nil || ch == nil || ch.Tip != lower || len(ch.Commits) != 1 {
		t.Fatalf("the task below keeps its own: %+v %v", ch, err)
	}
}

// A finish keeps the release notes of the task's own commits: every trailer with a sentence, not `none`, a line of another shape or a
// line outside the trailers.
func TestAFinishKeepsTheReleaseNotesOfItsCommits(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "worker-notes", "main")
	for i, message := range []string{
		"one\n\nRelease-note: new: not in the last paragraph\n\nRelease-note: new: The list: sorted\n  by name\nRelease-note: fixed: No more jumps\nCo-Authored-By: a <a@a>",
		"two\n\nRelease-note: none",
		"three\n\nRelease-note: see the list",
		"four",
	} {
		e.edit("go/a.go", i, i+1, "line")
		e.git("commit", "-q", "-m", message)
	}
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, "T1 handed to") {
		t.Fatalf("%q", got)
	}
	notes, err := db.ReleaseNotes(e.d, []int64{1})
	if got := fmt.Sprint(notes); err != nil || got != "map[1:[{new The list: sorted by name} {fixed No more jumps}]]" {
		t.Fatalf("%s %v", got, err)
	}
}

// A commit of the task's own that shares its author second and email with a commit recorded for another task is still its own: another
// task's commit is told by its sha, or by its key and subject.
func TestACommitSharingAnotherTasksAuthorKeyStaysOwn(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "worker-lower", "main")
	e.edit("go/a.go", 0, 1, "lower")
	e.git("commit", "-q", "-m", "lower", "--date=2026-01-01T10:00:00Z")
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, "T1 handed to") {
		t.Fatalf("%q", got)
	}
	e.plainTask(2, "worker-upper", "main")
	e.edit("go/a.go", 3, 4, "upper")
	e.git("commit", "-q", "-m", "upper", "--date=2026-01-01T10:00:00Z")
	upper := e.git("rev-parse", "HEAD")
	if got := e.finish(2, noRecord); !strings.HasPrefix(got, "T2 handed to") {
		t.Fatalf("%q", got)
	}
	ch, err := db.TaskChangeOf(e.d, 2)
	if err != nil || ch == nil || ch.Tip != upper || len(ch.Commits) != 1 || ch.Commits[0].SHA != upper {
		t.Fatalf("its own commit: %+v %v", ch, err)
	}
	lower, err := db.TaskChangeOf(e.d, 1)
	if err != nil || lower == nil || lower.Commits[0].Key != ch.Commits[0].Key {
		t.Fatalf("the same key: %+v %v", lower, err)
	}
	rewritten := lower.Commits[0]
	rewritten.SHA = "0000000000000000000000000000000000000000"
	if others, err := db.OthersCommit(e.d, 2, rewritten); err != nil || !others {
		t.Fatalf("the other task's commit rewritten, by its key and subject: %v %v", others, err)
	}
}

// A done that names its work records the branch's change when the task has none; a done that names no branch keeps a change recorded
// before (its land_by agent's done), and one that names a branch replaces it.
func TestADoneRecordsItsChangeOnlyWhereNoneIsKept(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "worker-done", "main")
	e.edit("go/a.go", 0, 1, "done")
	e.git("commit", "-q", "-m", "done")
	tip := e.git("rev-parse", "HEAD")
	if got := errText(e.as(e.worker, "task.done", fmt.Sprintf(`"task":1,"evidence":"built","commit":%q,"repo":%q,`, tip, e.repo))); got != "" {
		t.Fatal(got)
	}
	ch, err := db.TaskChangeOf(e.d, 1)
	if err != nil || ch == nil || ch.Tip != tip || ch.Branch != "worker-done" || len(ch.Commits) != 1 {
		t.Fatalf("the done's change: %+v %v", ch, err)
	}

	kept := db.RecordedChange{Task: 5, Repo: e.repo, Tip: "kept", Commits: ch.Commits[:1]}
	if err := db.RecordTaskChange(e.d, kept, 1); err != nil {
		t.Fatal(err)
	}
	other := finishRead{repo: e.repo, branch: "stack", change: gitrun.Change{Tip: ch.Tip, Base: ch.Base, ID: ch.Content}, commits: ch.Commits, names: true}
	tx, err := e.d.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := other.keepDone(tx, 5); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.TaskChangeOf(tx, 5); got.Tip != "kept" {
		t.Fatalf("a done naming no branch replaced the change kept: %+v", got)
	}
	other.branchNamed = true
	if err := other.keepDone(tx, 5); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.TaskChangeOf(tx, 5); got.Tip != tip || got.Branch != "stack" {
		t.Fatalf("a done naming its branch: %+v", got)
	}
}

// The changes of tasks finished before the daemon recorded them are filled once from the commits whose subject names them, landed or on
// a branch; a task with a change recorded keeps it, a number no task has is passed over, and a second run reads nothing.
func TestTheFillRecordsPastTasksFromTheirSubjectsOnce(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "one")
	e.commit(1)
	one := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("merge", "-q", "--ff-only", "t1")
	e.task(2)
	e.edit("go/a.go", 2, 3, "two")
	e.git("commit", "-q", "-m", "two (T2, T777)") // local-ref-ok: a fixture id no task has
	two := e.git("rev-parse", "HEAD")
	if n, err := fillRepo(e.d, e.repo); err != nil || n != 2 {
		t.Fatalf("filled %d %v", n, err)
	}
	if ch, err := db.TaskChangeOf(e.d, 1); err != nil || ch == nil || ch.Tip != one || len(ch.Commits) != 1 || ch.Commits[0].Subject != "part (T1)" {
		t.Fatalf("a landed task: %+v %v", ch, err)
	}
	if ch, err := db.TaskChangeOf(e.d, 2); err != nil || ch == nil || ch.Tip != two {
		t.Fatalf("a task on a branch: %+v %v", ch, err)
	}
	if ch, err := db.TaskChangeOf(e.d, knownTask); err != nil || ch == nil || ch.Tip == one || ch.Tip == two {
		t.Fatalf("the change recorded before: %+v %v", ch, err)
	}
	if ch, err := db.TaskChangeOf(e.d, 777); err != nil || ch != nil {
		t.Fatalf("no such task: %+v %v", ch, err)
	}
	if n, err := fillRepo(e.d, e.repo); err != nil || n != 0 {
		t.Fatalf("a second run: %d %v", n, err)
	}
}
