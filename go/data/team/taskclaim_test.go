package team

import "testing"

func TestMoveTaskRequiresTheCurrentDeviceAndClaim(t *testing.T) {
	_, q := keptHome(t)
	_, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 0, 'first')")
	must(t, err)
	moved, err := MoveTask(q, 1, "first", "second", 0)
	if err != nil || !moved {
		t.Fatalf("first move: %v %v", moved, err)
	}
	for _, from := range []string{"first", "second"} {
		moved, err = MoveTask(q, 1, from, "third", 0)
		if err != nil || moved {
			t.Fatalf("stale move from %s: %v %v", from, moved, err)
		}
	}
	var device string
	var claim int64
	must(t, q.QueryRow("SELECT device, claim FROM tasks WHERE id = 1").Scan(&device, &claim))
	if device != "second" || claim != 1 {
		t.Fatalf("device %q, claim %d", device, claim)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = 1")
	must(t, err)
	if moved, err = MoveTask(q, 1, "second", "third", 1); err != nil || moved {
		t.Fatalf("closed task moved: %v %v", moved, err)
	}
}
