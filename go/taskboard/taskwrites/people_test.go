package taskwrites

import (
	"fmt"
	"strings"
	"testing"
)

// On a board with several people a finish waits for the person the task answers to, and their OK, or an owner's, approves it; another
// member's comment does not. A removed person's task waits for an owner instead.
func TestATaskWaitsForItsOwnPersonsApproval(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (3, 'Lee', 'member', 0, NULL), (4, 'Gone', 'member', 0, 5)")
	task := func(id int, opener string) {
		t.Helper()
		exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'part', %q, %q, 1)", id, e.worker, opener))
		e.git("checkout", "-q", "-b", fmt.Sprintf("t%d", id), "main")
		e.write(fmt.Sprintf("apps/web/src/new%d.tsx", id), 3)
		e.commit(id)
		if got := e.finish(id, withRecord); !strings.HasPrefix(got, fmt.Sprintf("T%d is Ready", id)) {
			t.Fatal(got)
		}
	}
	comment := func(id int, by string) int64 {
		t.Helper()
		exec(t, e.d, fmt.Sprintf("INSERT INTO task_comments(task_id, author, body, created_at) VALUES(%d, %q, 'ship it', 1)", id, by))
		return int64(count(t, e.d, "SELECT MAX(id) FROM task_comments"))
	}
	ok := func(id int, mid int64) string {
		t.Helper()
		return errText(e.as(e.worker, "task.ok", fmt.Sprintf(`"task":%d,"comment":%d,`, id, mid)))
	}

	task(1, "p2")
	if e.holder(1) != "p2" {
		t.Fatalf("the Ready waits for %s, not the person who asked", e.holder(1))
	}
	if got := ok(1, comment(1, "p3")); !strings.Contains(got, "is not an approval") {
		t.Fatalf("another member's comment: %q", got)
	}
	if got := ok(1, comment(1, "p2")); got != "" {
		t.Fatal(got)
	}
	if e.holder(1) != e.lander || count(t, e.d, "SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND agent = 'p2'") != 1 {
		t.Fatalf("approved by the person who asked: held by %s", e.holder(1))
	}

	e.git("checkout", "-q", "main")
	task(2, "p2")
	if got := ok(2, comment(2, "p1")); got != "" {
		t.Fatalf("an owner approves any task: %q", got)
	}

	e.git("checkout", "-q", "main")
	task(3, "p4")
	if e.holder(3) != "p1" {
		t.Fatalf("a removed person's task waits for an owner, not %s", e.holder(3))
	}
}

// A person on the board may own a task or answer for it, and take it in a handoff; a removed person may not.
func TestAnyPersonOnTheBoardTakesTasks(t *testing.T) {
	e := newScreenEnv(t)
	exec(t, e.d, "INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (4, 'Gone', 'member', 0, 5)")
	if got := errText(e.as("", "task.new", `"owner":"p2","title":"pick one","body":"A or B?",`)); got != "" {
		t.Fatalf("an owner's task for a member: %q", got)
	}
	if count(t, e.d, "SELECT COUNT(*) FROM requests r JOIN task_requests l ON l.request_id = r.id JOIN tasks t ON t.id = l.task_id "+
		"WHERE t.owner = 'p2' AND r.requester = 'p1' AND r.target = 'p2'") != 1 {
		t.Fatal("its brief is a request from the owner to the member")
	}
	if got := errText(e.as("", "task.new", `"owner":"p4","title":"pick one","body":"A or B?",`)); got == "" {
		t.Fatal("a task for a removed person")
	}
	if got := errText(e.as(e.worker, "task.new", `"owner":"`+e.lander+`","reporter":"p2","title":"land it",`)); got != "" {
		t.Fatalf("a member answers for a task: %q", got)
	}
	e.task(9)
	if got := errText(e.as(e.worker, "task.handoff", `"task":9,"to":"p2","note":"yours to decide: A or B",`)); got != "" || e.holder(9) != "p2" {
		t.Fatalf("a handoff to a member: %q, held by %s", got, e.holder(9))
	}
	if got := errText(e.as(e.worker, "task.handoff", `"task":9,"to":"p4","note":"yours",`)); got == "" {
		t.Fatal("a handoff to a removed person")
	}
}
