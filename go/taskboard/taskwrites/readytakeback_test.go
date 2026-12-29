package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// readyTask1 is a screen env whose task 1 the worker finished to Ready, with task 2 open for it to wait on.
func readyTask1(t *testing.T) (*screenEnv, db.Review) {
	e := newScreenEnv(t)
	e.task(1)
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'the answer', ?, 'gp', 1)", e.checker)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	return e, e.review(1)
}

// tookBack fails unless task 1 left the founder for the worker with no verdict and the lander told nothing.
func (e *screenEnv) tookBack() {
	e.t.Helper()
	if r := e.review(1); r.Ready || r.Answered || e.holder(1) != e.worker {
		e.t.Fatalf("after the take-back %+v, held by %s", r, e.holder(1))
	}
	if n := count(e.t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND json_extract(payload, '$.task_id') = 1"); n != 0 {
		e.t.Fatal("a take-back is no verdict")
	}
	if n := count(e.t, e.d, "SELECT COUNT(*) FROM requests WHERE target = ?", e.lander); n != 0 {
		e.t.Fatal("the lander was told")
	}
}

// approveRefused fails unless an Approve naming the Ready's comment is refused with want.
func (e *screenEnv) approveRefused(comment int64, want string) {
	e.t.Helper()
	got := errText(e.as("", "task.ok", fmt.Sprintf(`"task":1,"ready":%d,`, comment)))
	if !strings.Contains(got, want) {
		e.t.Fatalf("Approve: %q, want %q", got, want)
	}
}

// The maker of a Ready takes it back with a pass that says why: no one else may, a plain comment of its own stays a comment, the old
// Ready can be approved neither before nor after a new finish of the same change makes one.
func TestTheMakerTakesItsReadyBack(t *testing.T) {
	e, first := readyTask1(t)
	if got := errText(e.as(e.worker, "task.comment.add", `"task":1,"text":"one more note",`)); got != "" {
		t.Fatalf("the maker's comment: %q", got)
	}
	if got := errText(e.as(e.checker, "task.turn.pop", `"task":1,"outcome":"pass","note":"hold",`)); !strings.Contains(got, "moves its turns") {
		t.Fatalf("another agent's pass: %q", got)
	}
	if got := errText(e.as(e.worker, "task.turn.pop", `"task":1,"outcome":"pass",`)); !strings.Contains(got, "says why") {
		t.Fatalf("a pass with no why: %q", got)
	}
	if got := errText(e.as(e.worker, "task.turn.pop", `"task":1,"outcome":"pass","note":"the answer changes it",`)); got != "" {
		t.Fatal(got)
	}
	e.tookBack()
	e.approveRefused(first.Comment, "took T1 back: the answer changes it")

	if got := e.finish(1, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("the same change again: %q", got)
	}
	r := e.review(1)
	if !r.Ready || r.Content != first.Content {
		t.Fatalf("the new Ready %+v", r)
	}
	e.approveRefused(first.Comment, "a newer result came")
}

// A new wait on a Ready task takes the Ready back, whoever records it; the task comes back to its maker, not the founder, when it ends.
func TestAWaitTakesAReadyBack(t *testing.T) {
	for name, by := range map[string]func(*screenEnv) string{
		"the maker": func(e *screenEnv) string { return e.worker },
		"a peer":    func(e *screenEnv) string { return e.checker },
		"the owner": func(*screenEnv) string { return "" },
	} {
		t.Run(name, func(t *testing.T) {
			e, first := readyTask1(t)
			r := e.as(by(e), "task.edit", `"task":1,"blocked_by":2,`)
			res, _ := r["result"].(map[string]any)
			if got := fmt.Sprint(errText(r), res["said"]); !strings.Contains(got, "Ready for the owner is taken back") {
				t.Fatal(got)
			}
			e.tookBack()
			e.approveRefused(first.Comment, "took T1 back: waits on T2: the answer")
			if n := count(t, e.d, "SELECT COUNT(*) FROM requests WHERE target = ? AND (send_now IS NOT NULL OR requester = 'p1')", e.worker); n != 0 {
				t.Fatal("the return is typed although the task waits")
			}
			if head, err := db.EffectiveTaskHead(e.d, e.worker); err != nil || head != nil {
				t.Fatalf("delivered while it waits: %+v %v", head, err)
			}
			if n := count(t, e.d, "SELECT COUNT(*) FROM agent_state WHERE agent = ? AND current_task = 1", e.worker); n != 0 {
				t.Fatal("the worker holds a waiting task")
			}
			if got := errText(e.as(by(e), "task.edit", `"task":1,"unblock":2,`)); got != "" {
				t.Fatal(got)
			}
			e.tookBack()
			head, err := db.EffectiveTaskHead(e.d, e.worker)
			if err != nil || head == nil || !strings.Contains(head.Body, "was taken back") {
				t.Fatalf("back to the maker: %+v %v", head, err)
			}
		})
	}
}

// A question to the founder is answered while the task waits, so a wait leaves it on.
func TestAWaitKeepsAQuestion(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'the answer', ?, 'gp', 1)", e.checker)
	if got := errText(e.as(e.worker, "task.comment.add", `"task":1,"text":"A or B?","turn":"p1",`)); got != "" {
		t.Fatal(got)
	}
	if got := errText(e.as(e.worker, "task.edit", `"task":1,"blocked_by":2,`)); got != "" {
		t.Fatal(got)
	}
	if e.holder(1) != "p1" {
		t.Fatalf("the question came off: held by %s", e.holder(1))
	}
}
