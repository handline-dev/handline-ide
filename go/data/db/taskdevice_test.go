package db

import "testing"

func TestMoveTaskRequiresTheCurrentDeviceAndClaim(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	ok(t, SetTaskDevice(q, task, "first"))
	moved, err := MoveTask(q, task, "first", "second", 0, "")
	if err != nil || !moved {
		t.Fatalf("first move: %v %v", moved, err)
	}
	for _, from := range []string{"first", "second"} {
		moved, err = MoveTask(q, task, from, "third", 0, "")
		if err != nil || moved {
			t.Fatalf("stale move from %s: %v %v", from, moved, err)
		}
	}
	var device string
	var claim int64
	ok(t, q.QueryRow("SELECT device, claim FROM tasks WHERE id = ?", task).Scan(&device, &claim))
	if device != "second" || claim != 1 {
		t.Fatalf("device %q, claim %d", device, claim)
	}
	read, err := GetTask(q, task)
	if err != nil || read.Device.String != "second" || read.Claim != 1 {
		t.Fatalf("task read: %+v %v", read, err)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = ?", task)
	ok(t, err)
	if moved, err = MoveTask(q, task, "second", "third", 1, ""); err != nil || moved {
		t.Fatalf("closed task moved: %v %v", moved, err)
	}
}

func TestClearTaskDeviceLetsGoOnlyOfTheNamedMachine(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	ok(t, SetTaskDevice(q, task, "first"))
	ok(t, ClearTaskDevice(q, task, "other"))
	if TaskDevice(q, task) != "first" {
		t.Fatal("another machine's clear leaves it")
	}
	ok(t, ClearTaskDevice(q, task, "first"))
	var claim int64
	ok(t, q.QueryRow("SELECT claim FROM tasks WHERE id = ?", task).Scan(&claim))
	if TaskDevice(q, task) != "" || claim != 1 {
		t.Fatalf("device %q claim %d", TaskDevice(q, task), claim)
	}
}
