package taskwrites

import (
	"fmt"
	"path/filepath"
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

// verdicts is how many verdicts task id has.
func (e *screenEnv) verdicts(id int) int {
	e.t.Helper()
	return count(e.t, e.d, fmt.Sprintf("SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND json_extract(payload, '$.task_id') = %d", id))
}

// rebasedHeld is the line a finish whose change is the OK'd one rebased is told by.
const rebasedHeld = "T1's change already has the owner's OK (content "

func TestHandoffFromAnotherWorktreeMustNameTheMovedBranch(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("first handoff: %q", got)
	}
	e.okd(1)
	oldTip := e.git("rev-parse", "t1")
	e.rebaseOnto(1, "apps/web/src/a.tsx", 13, 14)
	tip := e.git("rev-parse", "t1")
	other := filepath.Join(t.TempDir(), "other")
	e.git("worktree", "add", "-q", "-b", "other", other, "main")
	exec(t, e.d, fmt.Sprintf("UPDATE agent_state SET worktree = %q WHERE agent = %q", "r1::"+other, e.worker))

	want := "your worktree has none of this task's commits; branch t1 is now at " + tip + ": hand off with --branch t1"
	if got := e.finish(1, noRecord); !strings.Contains(got, want) || e.holder(1) != e.worker {
		t.Fatalf("handoff from the other worktree: %q, holder %q", got, e.holder(1))
	}
	if kept, err := db.TaskChangeOf(e.d, 1); err != nil || kept == nil || kept.Tip != oldTip {
		t.Fatalf("refused handoff's record: %+v, %v", kept, err)
	}
	e.git("checkout", "-q", "main")
	e.git("branch", "-f", "t1", "main")
	params := fmt.Sprintf(`"task":1,"to":%q,"branch":"t1",`, e.lander)
	if got := errText(e.as(e.worker, "task.handoff", params)); !strings.Contains(got, "branch t1 has none of this task's commits") || e.holder(1) != e.worker {
		t.Fatalf("handoff naming a branch with no task commits: %q, holder %q", got, e.holder(1))
	}
	e.git("branch", "-f", "t1", tip)
	result := e.as(e.worker, "task.handoff", params+fmt.Sprintf(`"note":%q,`, "rebased at "+tip))
	if got := errText(result); got != "" || e.holder(1) != e.lander || e.verdicts(1) != 1 {
		t.Fatalf("handoff naming the moved branch: %q, holder %q, %d verdicts", got, e.holder(1), e.verdicts(1))
	}
	if kept, err := db.TaskChangeOf(e.d, 1); err != nil || kept == nil || kept.Tip != tip {
		t.Fatalf("retried handoff's record: %+v, %v", kept, err)
	}
	if unapproved, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), tip); err != nil || len(unapproved) != 0 {
		t.Fatalf("land check for the new tip: %+v, %v", unapproved, err)
	}
}

// An OK'd screen change rebased onto a main that edited a line beside its hunk has a new content id but the same own lines: the OK
// holds, so it goes on with no record, no Ready and no new verdict, and the land check passes it. An edit of its own screen lines after
// that is a fix over the OK, an automatic OK with no record; a new screen file goes to the founder.
func TestAnOKHoldsThroughARebaseThatKeepsTheChangesOwnLines(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("%q", got)
	}
	e.okd(1)
	okd := e.review(1).Judged

	e.rebaseOnto(1, "apps/web/src/a.tsx", 13, 14)
	got := e.finish(1, noRecord)
	r := e.review(1)
	if !strings.HasPrefix(got, rebasedHeld) || !strings.Contains(got, "rebased from") || r.Judged != okd || r.Content != okd {
		t.Fatalf("a rebase beside the hunk: %q, %+v", got, r)
	}
	if !r.OK || r.Auto || e.verdicts(1) != 1 || e.holder(1) != e.lander {
		t.Fatalf("the founder's OK holds: %+v, %d verdicts", r, e.verdicts(1))
	}
	var note string
	if err := e.d.QueryRow("SELECT json_extract(payload, '$.note') FROM events WHERE kind = 'task_handoff' ORDER BY id DESC LIMIT 1").Scan(&note); err != nil ||
		!strings.HasPrefix(note, "Already has your OK: the approved change rebased") {
		t.Fatalf("the handoff's note: %q (%v)", note, err)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e.back(1)
	e.edit("apps/web/src/a.tsx", 11, 12, "bolder")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "with an automatic approval (a fix to a screen, 2 lines of at most 150 over the OK at") {
		t.Fatalf("one of its own lines changed: %q", got)
	}
	if r := e.review(1); !r.OK || !r.Auto || r.Judged != r.Content || e.verdicts(1) != 2 {
		t.Fatalf("the automatic OK over the founder's: %+v", r)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}
	e.back(1)
	e.write("apps/web/src/n.tsx", 3)
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") || !strings.Contains(got, "not a fix: a new file, apps/web/src/n.tsx") {
		t.Fatalf("a new screen file: %q", got)
	}
}

// After a Send back, a rebase that keeps the change's own lines still goes to the founder.
func TestARebaseAfterASendBackGoesToTheFounder(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	e.finish(1, noRecord)
	e.okd(1)
	e.edit("apps/web/src/a.tsx", 40, 41, "more")
	e.commit(1)
	e.finish(1, noRecord)
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	e.rebaseOnto(1, "apps/web/src/a.tsx", 42, 43)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") || !strings.Contains(got, "sent back by the owner") {
		t.Fatalf("%q", got)
	}
}

// Work with no screen in it, held for the founder as a story's sub-task, keeps its OK through such a rebase too (landok.Holds), and
// through an edit of its own lines: only screen lines ask again.
func TestAnOKOfOtherWorkHoldsThroughARebase(t *testing.T) {
	e := newScreenEnv(t)
	e.write("go/b.go", 20)
	e.git("commit", "-q", "-m", "more")
	e.task(1)
	exec(t, e.d, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id": 1, "draft": true}')`)
	e.edit("go/b.go", 5, 6, "daemon")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("%q", got)
	}
	e.okd(1)
	e.rebaseOnto(1, "go/b.go", 7, 8)
	s := readScreen(e.d, e.home, e.worker, 1, e.lander, "")
	if !s.held.Holds || !s.held.Rebased {
		t.Fatalf("read as kept: %+v", s.held)
	}
	if h, err := landok.Holds(e.d, e.repo, 1, s.change); err != nil || !h.Holds || !h.Rebased || h.Judged != e.review(1).Judged {
		t.Fatalf("Holds on the rebase: %+v %v", h, err)
	}
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, rebasedHeld) || e.holder(1) != e.lander || e.verdicts(1) != 1 {
		t.Fatalf("%q", got)
	}
	e.back(1)
	e.edit("go/b.go", 12, 13, "own")
	e.write("tools/layer-watch.json", 2)
	e.write("apps/web/test/b.test.tsx", 2)
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, rebasedHeld) || e.verdicts(1) != 1 {
		t.Fatalf("an own line outside the screens changed: %q", got)
	}
}

// A Send back recorded after the change was read is not covered by the OK read with it.
func TestASendBackAfterTheReadIsReady(t *testing.T) {
	e := newScreenEnv(t)
	e.draft(1)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(1)
	ch := e.read(1).change
	e.okAt(1, ch)
	s := e.read(1)
	if err := db.AddVerdict(e.d, 1, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	if g := e.gate(1, s, noRecord); g.kind != gateReady || g.why != "sent back by the owner" {
		t.Fatalf("a Send back after the read still keeps the OK: %+v", g)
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

// A conflict fix that keeps the change's own line over the one main edited holds the OK; one that writes a line of both sides is a fix
// over it; after a Send back a fix of main's lines only goes to the founder.
func TestAnOKHoldsThroughAConflictFixOfMainsLinesOnly(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 10, 12, "badge")
	e.commit(1)
	e.finish(1, noRecord)
	e.okd(1)

	e.redoneOnto(1, "apps/web/src/a.tsx", 10, 11, 10, 12, "badge")
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, rebasedHeld) || e.holder(1) != e.lander {
		t.Fatalf("its own line kept over main's: %q", got)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e.back(1)
	e.redoneOnto(1, "apps/web/src/a.tsx", 11, 12, 10, 12, "badge main")
	if got := e.finish(1, noRecord); !strings.Contains(got, "with an automatic approval (a fix to a screen") {
		t.Fatalf("a line of both sides: %q", got)
	}
	e.back(1)
	if err := db.AddVerdict(e.d, 1, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	e.redoneOnto(1, "apps/web/src/a.tsx", 12, 13, 10, 12, "badge main")
	if got := e.finish(1, noRecord); !strings.Contains(got, "sent back by the owner") {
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
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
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

// An OK of a stack holds for its upper task once the lower one landed on its own, the same lines under another commit: it goes on as
// it is, and the land check passes it; when the lower one landed with a line changed, the upper change takes it over the OK as a fix.
// The upper change with a new screen file goes to the founder.
func TestAnOKHoldsWhenPartOfTheStackLandedFirst(t *testing.T) {
	e := newScreenEnv(t)
	e.onStack("badge")
	got := e.finish(1, noRecord)
	if !strings.HasPrefix(got, rebasedHeld) || e.holder(1) != e.lander {
		t.Fatalf("the stack's lower part landed: %q", got)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("the land check: %+v %v", u, err)
	}

	e = newScreenEnv(t)
	e.onStack("badge")
	e.write("apps/web/src/m.tsx", 3)
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("a new screen file: %q", got)
	}

	e = newScreenEnv(t)
	e.onStack("other")
	if got := e.finish(1, noRecord); !strings.Contains(got, "with an automatic approval (a fix to a screen") {
		t.Fatalf("the lower part landed with a line changed, which the upper change takes from main: %q", got)
	}
}
