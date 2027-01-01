package db

import "testing"

func TestTaskReopenMarkChangesOnlyForThatTask(t *testing.T) {
	q := open(t)
	first, err := TaskReopenMark(q, 7)
	if err != nil || first != 0 {
		t.Fatalf("initial=%d err=%v", first, err)
	}
	if _, err := AddEvent(q, "a", "reopen_task", KV{K: "task_id", V: 8}); err != nil {
		t.Fatal(err)
	}
	if mark, err := TaskReopenMark(q, 7); err != nil || mark != 0 {
		t.Fatalf("other task mark=%d err=%v", mark, err)
	}
	if _, err := AddEvent(q, "a", "reopen_task", KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	if mark, err := TaskReopenMark(q, 7); err != nil || mark == 0 {
		t.Fatalf("reopen mark=%d err=%v", mark, err)
	}
}
