package reads

import (
	"strings"
	"testing"
)

// A task the founder only holds (a todo of their own, its brief kept settled) asks them nothing: no wait on them, no "you" status, no
// needs-you count, no founder stretch in its time. Their turn on top, or a decision raised for them, still waits on them.
func TestOnlyAQuestionOpenToTheFounderWaitsOnThem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES"+
		"(1, 'my todo', 'p1', 'p1', 100, 'p1'), (2, 'look at it', 'bob', 'amy', 100, 'amy'), (3, 'pick one', 'p1', 'bob', 100, 'p1')")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES"+
		"(1, 100, 'p1', 'p1', 'my todo', 'withdrawn', 'task'), (3, 120, 'bob', 'p1', 'pick one', 'queued', 'task')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (3, 3)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'look', 'bob', 110)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(110, 'bob', 'task_turn_push', '{"task_id": 2, "to": "p1"}')`)
	for id, founder := range map[int64]bool{1: false, 2: true, 3: true} {
		task, _ := clockOf(t, e, id)
		w, _ := task["waiting"].(map[string]any)
		st, _ := task["status"].(map[string]any)
		if waits := w != nil && w["on"] == "founder"; waits != founder || (st["reason"] == "you") != founder {
			t.Errorf("T%d: waiting %v, status %v; want founder %v", id, task["waiting"], st, founder)
		}
	}
	if needs, _, err := e.needsYouAndDrafts(); err != nil || needs != 2 {
		t.Errorf("needs you %d (%v), want 2: the turn and the decision, not the todo", needs, err)
	}
	for _, s := range segmentsOf(t, e, 1, 200) {
		if strings.Contains(s, waitFounder) {
			t.Errorf("the todo's time has a founder stretch: %s", s)
		}
	}
	if s := strings.Join(segmentsOf(t, e, 2, 200), "\n"); !strings.Contains(s, waitFounder) {
		t.Errorf("the turn's time has no founder stretch:\n%s", s)
	}
}

// Another person's turn is not the founder's question; a todo opened before its brief was kept settled still asks no one; a member counts
// the task an agent asked them on.
func TestAQuestionIsOpenOnlyToThePersonItIsFor(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, expects) VALUES"+
		"(1, 'hers to look', 'bob', 'amy', 100, 'amy', 'report'), (2, 'old todo', 'p1', 'p1', 100, 'p1', 'report'), "+
		"(3, 'for kim', 'p2', 'bob', 100, 'bob', 'report')")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p2', 'look', 'bob', 110)")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind) VALUES"+
		"(2, 100, 'p1', 'p1', 'old todo', 'queued', 'task'), (3, 100, 'bob', 'p2', 'for kim', 'queued', 'task')")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(2, 2), (3, 3)")
	for _, id := range []int64{1, 2} {
		task, _ := clockOf(t, e, id)
		if w, _ := task["waiting"].(map[string]any); w != nil && w["on"] == "founder" {
			t.Errorf("T%d waits on the founder: %v", id, w)
		}
	}
	if items, n, err := e.ForYou(); err != nil || n != 0 {
		t.Errorf("the founder's for-you %v (%d, %v), want none: the old todo asks them nothing", items, n, err)
	}
	kim := *e
	kim.Person = "p2"
	if needs, _, err := kim.needsYouAndDrafts(); err != nil || needs != 2 {
		t.Errorf("Kim's needs you %d (%v), want 2: her turn and the task asked of her", needs, err)
	}
}
