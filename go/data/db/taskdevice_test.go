package db

import "testing"

func TestMoveTaskRequiresTheCurrentDeviceAndClaim(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	ok(t, SetTaskDevice(q, task, "first"))
	moved, err := MoveTask(q, task, "first", "second", 0, "", "p1")
	if err != nil || !moved {
		t.Fatalf("first move: %v %v", moved, err)
	}
	for _, from := range []string{"first", "second"} {
		moved, err = MoveTask(q, task, from, "third", 0, "", "p1")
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
	if err != nil || read.Device.String != "second" || read.DeviceBy.String != "p1" || read.Claim != 1 {
		t.Fatalf("task read: %+v %v", read, err)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = ?", task)
	ok(t, err)
	if moved, err = MoveTask(q, task, "second", "third", 1, "", "p1"); err != nil || moved {
		t.Fatalf("closed task moved: %v %v", moved, err)
	}
}

func TestClearTaskDeviceLetsGoOnlyOfTheNamedMachine(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	ok(t, SetTaskDeviceBy(q, task, "first", "p1"))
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
	read, err := GetTask(q, task)
	if err != nil || read.DeviceBy.Valid {
		t.Fatalf("choice after clear: %+v %v", read, err)
	}
}

func TestPersonMovedTaskPassesTheStartLimitOnlyUntilItsClaimStarts(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	const start = true
	ok(t, SetCurrentTask(q, "a", task, start))
	ok(t, SetTaskDeviceBy(q, task, "machine", "p1"))
	if yes, err := PersonMovedUnstarted(q, "a"); err != nil || yes {
		t.Fatalf("new task: %v %v", yes, err)
	}
	_, err := AddEvent(q, "p1", "task_device_moved", KV{K: "task_id", V: task}, KV{K: "claim", V: 0})
	ok(t, err)
	if yes, err := PersonMovedUnstarted(q, "a"); err != nil || !yes {
		t.Fatalf("moved task: %v %v", yes, err)
	}
	_, err = q.Exec("INSERT INTO task_refs(task, claim, ref, started_at) VALUES(?, 0, 'ref', 1)", task)
	ok(t, err)
	if yes, err := PersonMovedUnstarted(q, "a"); err != nil || yes {
		t.Fatalf("started task: %v %v", yes, err)
	}
}
