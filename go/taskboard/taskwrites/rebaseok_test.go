package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/landok"
)

// rebaseOnto moves main on by editing lines [from, to) of name there, and rebases task id's branch onto it.
func (e *screenEnv) rebaseOnto(id int, name string, from, to int) {
	e.t.Helper()
	e.git("checkout", "-q", "main")
	e.edit(name, from, to, "main")
	e.git("commit", "-q", "-m", "main moves on")
	e.git("checkout", "-q", fmt.Sprintf("t%d", id))
	e.git("rebase", "-q", "main")
}

// okd has the founder OK task id's Ready, and hands it back to the worker.
func (e *screenEnv) okd(id int) {
	e.t.Helper()
	if got := errText(e.as("", "task.ok", fmt.Sprintf(`"task":%d,`, id))); got != "" {
		e.t.Fatal(got)
	}
	e.back(id)
}

func (e *screenEnv) keptOK(s screenRead) bool {
	e.t.Helper()
	tx, err := e.d.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	defer tx.Rollback()
	ok, err := keptOK(tx, 1, s)
	if err != nil {
		e.t.Fatal(err)
	}
	return ok
}

// An OK'd screen change rebased onto a main that edited a line beside its hunk has a new content id but the same own lines: its
// handoff is an automatic OK for the new id, with no record, and the land check passes it. A change of one of its own lines after
// that still needs what it needed before.
func TestAnOKHoldsThroughARebaseThatKeepsTheChangesOwnLines(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("%q", got)
	}
	e.okd(1)
	okd := e.review(1).Judged

	e.rebaseOnto(1, "apps/web/src/a.tsx", 13, 14)
	got := e.finish(1, false)
	r := e.review(1)
	if !strings.Contains(got, "with an automatic approval (the approved change rebased") || r.Content == okd {
		t.Fatalf("a rebase beside the hunk: %q, content %s was %s", got, r.Content, okd)
	}
	if !r.OK || !r.Auto || r.Judged != r.Content || e.holder(1) != e.lander {
		t.Fatalf("the automatic OK: %+v", r)
	}
	var why string
	if err := e.d.QueryRow("SELECT json_extract(payload, '$.why') FROM events WHERE kind = 'task_verdict' ORDER BY id DESC LIMIT 1").Scan(&why); err != nil || why != "rebase" {
		t.Fatalf("the verdict names %q (%v)", why, err)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e.back(1)
	e.edit("apps/web/src/a.tsx", 11, 12, "bolder")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") || !strings.Contains(got, "no fresh-eyes record") {
		t.Fatalf("one of its own lines changed: %q", got)
	}
}

// After a Send back, a rebase that keeps the change's own lines still goes to the founder.
func TestARebaseAfterASendBackGoesToTheFounder(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	e.finish(1, false)
	e.okd(1)
	e.edit("apps/web/src/a.tsx", 40, 41, "more")
	e.commit(1)
	e.finish(1, false)
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	e.rebaseOnto(1, "apps/web/src/a.tsx", 42, 43)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") || !strings.Contains(got, "sent back by the founder") {
		t.Fatalf("%q", got)
	}
}

// Work with no screen in it, held for the founder as a story's sub-task, keeps its OK through such a rebase too, unless the verdict
// changed after the change was read.
func TestAnOKOfOtherWorkHoldsThroughARebase(t *testing.T) {
	e := newScreenEnv(t)
	e.write("go/b.go", 20)
	e.git("commit", "-q", "-m", "more")
	e.task(1)
	exec(t, e.d, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id": 1, "draft": true}')`)
	e.edit("go/b.go", 5, 6, "daemon")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("%q", got)
	}
	e.okd(1)
	e.rebaseOnto(1, "go/b.go", 7, 8)
	s := readScreen(e.d, e.home, e.worker, 1, e.lander)
	if !s.kept || !e.keptOK(s) {
		t.Fatalf("read as kept: %+v", s)
	}
	if got := e.finish(1, false); !strings.Contains(got, "with an automatic approval (the approved change rebased") || e.holder(1) != e.lander {
		t.Fatalf("%q", got)
	}
	e.back(1)
	e.edit("go/b.go", 12, 13, "own")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("an own line changed: %q", got)
	}
	if err := db.AddVerdict(e.d, 1, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	if e.keptOK(s) {
		t.Fatal("a Send back after the read still keeps the OK")
	}
}

// redoneOnto moves main on by editing lines [from, to) of name there, and puts task id's branch on it with its own edit of lines
// [own, ownTo) redone as word: a rebase whose conflict was fixed by hand.
func (e *screenEnv) redoneOnto(id int, name string, from, to, own, ownTo int, word string) {
	e.t.Helper()
	e.git("checkout", "-q", "main")
	e.edit(name, from, to, "main")
	e.git("commit", "-q", "-m", "main moves on")
	e.git("checkout", "-q", fmt.Sprintf("t%d", id))
	e.git("reset", "-q", "--hard", "main")
	e.edit(name, own, ownTo, word)
	e.commit(id)
}

// A conflict fix that keeps the change's own line over the one main edited holds the OK; one that writes a line of both sides goes to
// the founder, and after a Send back so does a fix of main's lines only.
func TestAnOKHoldsThroughAConflictFixOfMainsLinesOnly(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	e.finish(1, false)
	e.okd(1)

	e.redoneOnto(1, "apps/web/src/a.tsx", 10, 11, 10, 12, "badge")
	if got := e.finish(1, false); !strings.Contains(got, "with an automatic approval (the approved change rebased") || e.holder(1) != e.lander {
		t.Fatalf("its own line kept over main's: %q", got)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e.back(1)
	e.redoneOnto(1, "apps/web/src/a.tsx", 11, 12, 10, 12, "badge main")
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("a line of both sides: %q", got)
	}
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	e.redoneOnto(1, "apps/web/src/a.tsx", 12, 13, 10, 12, "badge main")
	if got := e.finish(1, false); !strings.Contains(got, "sent back by the founder") {
		t.Fatalf("after a Send back: %q", got)
	}
}

// onStack builds task 1 over another task's commit not landed (lines 10-12 of a.tsx and a new file), with its own line 30, and has the
// founder OK the whole stack; then that lower commit lands on main alone, its lines 10-12 written as word, and task 1's branch is put on
// main with only its own line.
func (e *screenEnv) onStack(word string) {
	e.t.Helper()
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.write("apps/web/src/n.tsx", 3)
	e.git("commit", "-q", "-m", "lower part")
	e.edit("apps/web/src/a.tsx", 30, 31, "upper")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		e.t.Fatalf("%q", got)
	}
	e.okd(1)
	e.git("checkout", "-q", "main")
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.edit("apps/web/src/a.tsx", 11, 12, word)
	e.write("apps/web/src/n.tsx", 3)
	e.git("commit", "-q", "-m", "lower part lands")
	e.git("checkout", "-q", "t1")
	e.git("reset", "-q", "--hard", "main")
	e.edit("apps/web/src/a.tsx", 30, 31, "upper")
	e.commit(1)
}

// An OK of a stack holds for its upper task once the lower one landed on its own, the same lines under another commit: an automatic
// OK the land check passes. The upper change with a line more, or a lower one that landed with a line of its own changed, goes to the
// founder.
func TestAnOKHoldsWhenPartOfTheStackLandedFirst(t *testing.T) {
	e := newScreenEnv(t)
	e.onStack("badge")
	got := e.finish(1, false)
	if !strings.Contains(got, "with an automatic approval (the approved change rebased") || e.holder(1) != e.lander {
		t.Fatalf("the stack's lower part landed: %q", got)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e = newScreenEnv(t)
	e.onStack("badge")
	e.edit("apps/web/src/a.tsx", 31, 32, "more")
	e.commit(1)
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("a line more: %q", got)
	}

	e = newScreenEnv(t)
	e.onStack("other")
	if got := e.finish(1, false); !strings.Contains(got, "is Ready for the founder") {
		t.Fatalf("the lower part landed with a line changed: %q", got)
	}
}
