package db

import (
	"fmt"
	"testing"
)

func TestTaskDeviceFallsBackToTheOpenCurrentSession(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	if device, err := EffectiveTaskDevice(q, task, "main"); err != nil || device != "" {
		t.Fatalf("unplaced task device %q: %v", device, err)
	}
	const current = true
	ok(t, SetCurrentTask(q, "a", task, current))
	_, err := q.Exec("UPDATE agent_state SET terminal = 'pane', node = 'remote' WHERE agent = 'a'")
	ok(t, err)
	if device, err := EffectiveTaskDevice(q, task, "main"); err != nil || device != "remote" {
		t.Fatalf("session device %q: %v", device, err)
	}
	_, err = q.Exec("UPDATE agent_state SET node = NULL WHERE agent = 'a'")
	ok(t, err)
	if device, err := EffectiveTaskDevice(q, task, "main"); err != nil || device != "main" {
		t.Fatalf("local session device %q: %v", device, err)
	}
	if TaskDevice(q, task) != "" {
		t.Fatal("reading the session pinned the task")
	}
	if moved, err := MoveTaskFromSession(q, task, "a", "remote", "target", "main", 0, "", "p1"); err != nil || moved {
		t.Fatalf("stale session moved: %v %v", moved, err)
	}
	if moved, err := MoveTaskFromSession(q, task, "a", "main", "target", "main", 0, "", "p1"); err != nil || !moved {
		t.Fatalf("current session did not move: %v %v", moved, err)
	}
	_, err = q.Exec("UPDATE agent_state SET terminal = NULL WHERE agent = 'a'") // a move closes the session it leaves
	ok(t, err)
	if device, err := EffectiveTaskDevice(q, task, "main"); err != nil || device != "target" {
		t.Fatalf("kept device %q: %v", device, err)
	}
}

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

// Each way a task leaves a machine drops the reason it waits there; a move that changes nothing keeps it.
func TestLeavingADeviceDropsTheKeptWaitReason(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	const current = true
	ok(t, SetCurrentTask(q, "a", task, current))
	_, err := q.Exec("UPDATE agent_state SET terminal = 'pane', node = 'first' WHERE agent = 'a'")
	ok(t, err)
	name := fmt.Sprintf("taskhold:%d", task)
	const drops, keeps = true, false
	leaves := func(how string, move func() error, want bool) {
		t.Helper()
		ok(t, SetMeta(q, name, "held"))
		ok(t, move())
		_, kept, err := Meta(q, name)
		ok(t, err)
		if kept == want {
			t.Fatalf("%s: reason kept %v", how, kept)
		}
	}
	leaves("stale move", func() error { _, err := MoveTask(q, task, "other", "second", 0, "", "p1"); return err }, keeps)
	leaves("session move", func() error {
		_, err := MoveTaskFromSession(q, task, "a", "first", "second", "main", 0, "", "p1")
		return err
	}, drops)
	leaves("kept move", func() error { _, err := MoveTask(q, task, "second", "third", 1, "", "p1"); return err }, drops)
	leaves("another's clear", func() error { return ClearTaskDevice(q, task, "other") }, keeps)
	leaves("clear", func() error { return ClearTaskDevice(q, task, "third") }, drops)
}

func TestWorkMovesATaskKeptElsewhereButNotOneAPersonPlaced(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	ok(t, SetTaskDevice(q, task, "former"))
	ok(t, KeepTaskOnWork(q, task, "runner"))
	if device := TaskDevice(q, task); device != "runner" {
		t.Fatalf("device %q", device)
	}
	ok(t, KeepTaskDeviceBy(q, task, "chosen", "p1"))
	ok(t, KeepTaskOnWork(q, task, "runner"))
	if device := TaskDevice(q, task); device != "chosen" {
		t.Fatalf("a person's choice moved to %q", device)
	}
}
