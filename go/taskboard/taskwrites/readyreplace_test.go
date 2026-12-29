package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// The agent that made a Ready finishes it again with another change: the Ready moves to the new note, with its content and tip, and the
// founder's turn with it; the old note stays. The same change, or another agent, is refused; a small fix with its record still waits for
// him; and an answer pressed on the older Ready is refused.
func TestANewerFinishReplacesTheReady(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	first := e.review(1)

	if got := e.finish(1, noRecord); !strings.Contains(got, "this result is already the one Ready") {
		t.Fatalf("the same change: %q", got)
	}
	got := errText(e.as(e.lander, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"mine now",`, e.lander)))
	if !strings.Contains(got, "waits for their Approve or Send back") {
		t.Fatalf("another agent: %q", got)
	}

	e.edit("apps/web/src/a.tsx", 10, 12, "spacing") // a small fix with its record: no automatic approval while he looks
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "is Ready for human") || !strings.Contains(got, "replaces the result") {
		t.Fatalf("the replace: %q", got)
	}
	r := e.review(1)
	if !r.Ready || r.Auto || r.Comment == first.Comment || r.Content == first.Content || r.Tip != e.git("rev-parse", "t1") || e.holder(1) != "p1" {
		t.Fatalf("after the replace %+v, was %+v, held by %s", r, first, e.holder(1))
	}
	turns, err := db.Turns(e.d, 1)
	if err != nil || len(turns) != 1 || turns[0].Comment != r.Comment {
		t.Fatalf("the founder's turn: %+v %v", turns, err)
	}
	if n := count(t, e.d, "SELECT COUNT(*) FROM task_comments WHERE task_id = 1 AND id IN (?, ?)", first.Comment, r.Comment); n != 2 {
		t.Fatalf("both notes kept: %d", n)
	}

	for _, call := range []struct{ method, params string }{
		{"task.ok", fmt.Sprintf(`"task":1,"ready":%d,`, first.Comment)},
		{"task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, first.Comment)},
	} {
		if got := errText(e.as("", call.method, call.params)); got != "a newer result came: look again" {
			t.Fatalf("%s on the older Ready: %q", call.method, got)
		}
	}
	if got := errText(e.as("", "task.ok", fmt.Sprintf(`"task":1,"ready":%d,`, r.Comment))); got != "" {
		t.Fatal(got)
	}
	if r := e.review(1); !r.OK || r.Judged != r.Content || e.holder(1) != e.lander {
		t.Fatalf("his OK of the newer one: %+v", r)
	}
}

func TestNoScreenStillReplacesTheReady(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/b.ts", 0, 1, "first")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "Ready for human") {
		t.Fatal(got)
	}
	first := e.review(1)
	e.edit("apps/web/src/b.ts", 1, 2, "second")
	e.commit(1)
	got := e.handoff(1, e.lander, `"no_screen":"no visible change",`)
	if !strings.Contains(got, "replaces the result") || !e.review(1).Ready || e.review(1).Auto || e.review(1).Comment == first.Comment {
		t.Fatalf("replacement: %s %+v", got, e.review(1))
	}
}

func TestAReplacementRecordsItsChangeAndReleasesTheOldCommits(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "first-result", "main")
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.git("commit", "-q", "-m", "first result")
	first := e.git("rev-parse", "HEAD")
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}

	e.git("checkout", "-q", "-b", "new-result", "main")
	e.edit("apps/web/src/a.tsx", 10, 12, "spacing")
	e.git("commit", "-q", "-m", "new result")
	replacement := e.git("rev-parse", "HEAD")

	assertChange := func(branch, tip string) {
		t.Helper()
		change, err := db.TaskChangeOf(e.d, 1)
		if err != nil || change == nil || change.Branch != branch || change.Tip != tip ||
			len(change.Commits) != 1 || change.Commits[0].SHA != tip {
			t.Fatalf("recorded change: %+v %v, want %s at %s", change, err, branch, tip)
		}
	}
	params := fmt.Sprintf(`"task":1,"to":%q,"branch":"new-result",`+e.pictures(), e.lander)
	if got := errText(e.as(e.worker, "task.handoff", params)); !strings.Contains(got, "say in note what you did") {
		t.Fatalf("replacement without a note: %q", got)
	}
	assertChange("first-result", first)

	if got := errText(e.as(e.worker, "task.handoff", params+`"note":"new result",`)); got != "" {
		t.Fatal(got)
	}
	assertChange("new-result", replacement)

	e.plainTask(2, "reclaimed-result", "first-result")
	if got := e.finish(2, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	change, err := db.TaskChangeOf(e.d, 2)
	if err != nil || change == nil || len(change.Commits) != 1 || change.Commits[0].SHA != first {
		t.Fatalf("the next task's change: %+v %v", change, err)
	}
}

// A story's sub-task with no screen work is replaced the same way, never skipping the founder, and its replacement is marked so its OK
// is no first-look OK; a Send back given on the Ready shown goes through.
func TestANonScreenReadyIsReplacedAndMarked(t *testing.T) {
	e := newScreenEnv(t)
	e.task(2)
	exec(t, e.d, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id":2,"draft":true}')`)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(2)
	if got := e.finish(2, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	first := e.review(2)
	e.edit("go/a.go", 2, 3, "more")
	e.commit(2)
	if got := e.finish(2, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("the replace: %q", got)
	}
	r := e.review(2)
	if !r.Ready || r.Comment == first.Comment || r.Content == first.Content {
		t.Fatalf("after the replace %+v", r)
	}
	if n := count(t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_ready' AND json_extract(payload, '$.comment') = ? "+"AND json_extract(payload, '$.replaces') = 1", r.Comment); n != 1 {
		t.Fatalf("the replacement is not marked: %d", n)
	}
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":2,"note":"again","ready":%d,`, r.Comment))); got != "" {
		t.Fatal(got)
	}
}
