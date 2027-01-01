package taskwrites

import (
	"database/sql"
	"testing"
)

func TestInheritedBlockerJoinsItsStory(t *testing.T) {
	for _, test := range []struct {
		name, part, owner string
		parent            int64
		wantParent        int64
		wantWait          bool
	}{
		{"open story", "open", "a2", 0, 1, false},
		{"done story", "done", "a2", 0, 1, true},
		{"existing parent", "open", "a2", 4, 4, false},
		{"check agent", "open", "a1", 0, 0, false},
		{"gate", "open", "gate", 0, 0, false},
		{"no story", "", "a2", 0, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			q, _, run := reportEnv(t,
				"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)",
				"INSERT INTO agents(id, workspace, name, role, owner, created_at) VALUES(1, 1, 'reviewer', 'check', 'p1', 0), (2, 1, 'builder', 'work', 'p1', 0)",
				"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, NULL, 'p1'), (2, 'waiter', 'w', 'boss', 1, 1, 1, 'boss'), (4, 'other parent', 'w', 'boss', 1, NULL, NULL, 'boss')")
			execArgs(t, q, "UPDATE tasks SET own_part = NULLIF(?, '') WHERE id = 1", test.part)
			execArgs(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, queued_by) VALUES(3, 'blocker', ?, 'boss', 1, NULLIF(?, 0), 'boss')", test.owner, test.parent)
			said(t, run("boss", "task.edit", "block", `,"task":2,"blocked_by":3`))
			var parent sql.NullInt64
			if err := q.QueryRow("SELECT parent_task FROM tasks WHERE id = 3").Scan(&parent); err != nil || parent.Int64 != test.wantParent {
				t.Fatalf("parent %v, want %d: %v", parent, test.wantParent, err)
			}
			waits := count(t, q, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 1 AND blocks_on = 3") > 0
			if waits != test.wantWait {
				t.Fatalf("story waits on blocker %t", waits)
			}
			said(t, run("boss", "task.edit", "unblock", `,"task":2,"unblock":3`))
			if err := q.QueryRow("SELECT parent_task FROM tasks WHERE id = 3").Scan(&parent); err != nil || parent.Int64 != test.wantParent {
				t.Fatalf("parent after unblock %v: %v", parent, err)
			}
		})
	}
}

func TestInheritedBlockerBringsItsChildrenIntoTheRequest(t *testing.T) {
	q, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, parent_task, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', NULL, 'p1'), (2, 'waiter', 'w', 'boss', 1, 1, NULL, 1, 'boss'), (3, 'blocker', 'w', 'boss', 1, NULL, NULL, NULL, 'boss'), (4, 'child', 'w', 'boss', 1, NULL, NULL, 3, 'boss')")
	said(t, run("boss", "task.edit", "block", `,"task":2,"blocked_by":3`))
	if count(t, q, "SELECT COUNT(*) FROM tasks WHERE (id = 3 AND parent_task = 1 OR id = 4 AND parent_task = 3) AND request = 1") != 2 {
		t.Fatal("the blocker and its child did not join the story")
	}
}

func TestExistingRequestAttributionDoesNotMoveTheBlocker(t *testing.T) {
	q, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1'), (2, 'waiter', 'w', 'boss', 1, 1, NULL, 'boss'), (3, 'blocker', 'w', 'boss', 1, 1, NULL, 'boss')")
	said(t, run("boss", "task.edit", "block", `,"task":2,"blocked_by":3`))
	if count(t, q, "SELECT COUNT(*) FROM tasks WHERE id = 3 AND request = 1 AND parent_task IS NULL") != 1 {
		t.Fatal("a previously attributed blocker was moved")
	}
}

func TestInheritedBlockerCycleKeepsTheWaitBesideTheStory(t *testing.T) {
	q, _, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1'), (2, 'waiter', 'w', 'boss', 1, 1, NULL, 'boss'), (3, 'blocker', 'w', 'boss', 1, NULL, NULL, 'boss'), (4, 'outside', 'mgr', 'boss', 1, 4, 'open', 'boss')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task, queued_by) VALUES(5, 'child', 'w', 'boss', 1, NULL, 3, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 4, 1), (4, 1, 1)")
	said(t, run("boss", "task.edit", "block", `,"task":2,"blocked_by":3`))
	if count(t, q, "SELECT COUNT(*) FROM tasks WHERE id = 3 AND request = 1 AND parent_task IS NULL") != 1 ||
		count(t, q, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 2 AND blocks_on = 3") != 1 {
		t.Fatal("the accepted wait or the unplaced blocker was lost")
	}
	if count(t, q, "SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND json_extract(payload, '$.task_id') = 3") != 0 {
		t.Fatal("the refused placement left an edit event")
	}
	if count(t, q, "SELECT COUNT(*) FROM tasks WHERE id = 5 AND request IS NULL AND parent_task = 3") != 1 ||
		count(t, q, "SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND json_extract(payload, '$.task_id') = 5") != 0 {
		t.Fatal("the refused placement changed the child")
	}
}

func TestFinishedStoryReleasesItsHolderForInheritedBlocker(t *testing.T) {
	q, f, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by, sent_at) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1', 1), (2, 'waiter', 'w', 'boss', 1, 1, NULL, 'boss', NULL), (3, 'blocker', 'w', 'boss', 1, NULL, NULL, 'boss', NULL)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('boss', 'RUNNING', 1, 1)")
	said(t, run("boss", "task.edit", "block", `,"task":2,"blocked_by":3`))
	if count(t, q, "SELECT COUNT(*) FROM agent_state WHERE agent = 'boss' AND current_task IS NULL") != 1 {
		t.Fatalf("story holder was not released: %+v", f.edited)
	}
	if count(t, q, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 1 AND blocks_on = 3") != 1 {
		t.Fatal("the finished story does not wait for its work")
	}
}
