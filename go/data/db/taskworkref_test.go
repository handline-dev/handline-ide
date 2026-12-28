package db

import (
	"strings"
	"testing"
)

func TestWorkRefsPinTheMovedClaimAndIgnoreLateReports(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	claim, ref, from, err := WorkRef(q, task)
	ok(t, err)
	if claim != 0 || !strings.HasPrefix(ref, "refs/handline/") || from != "" {
		t.Fatalf("first claim: %d %q %q", claim, ref, from)
	}
	_, same, _, err := WorkRef(q, task)
	ok(t, err)
	if same != ref {
		t.Fatal("the same claim changed ref")
	}
	ok(t, NoteWorkPushed(q, task, claim, ref, "before", 10))
	ok(t, CloseWorkRef(q, task, claim, "pinned", 11))
	_, err = q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task)
	ok(t, err)
	ok(t, NoteWorkPushed(q, task, claim, ref, "late", 12))
	next, nextRef, from, err := WorkRef(q, task)
	ok(t, err)
	if next != 1 || nextRef == ref || from != "pinned" {
		t.Fatalf("next claim: %d %q from %q", next, nextRef, from)
	}
	ok(t, CloseWorkRef(q, task, 1, "", 13))
	_, err = q.Exec("UPDATE tasks SET claim = 2 WHERE id = ?", task)
	ok(t, err)
	_, _, from, err = WorkRef(q, task)
	ok(t, err)
	if from != "pinned" {
		t.Fatalf("a second move lost the first pin: %q", from)
	}
	if err = CloseWorkRef(q, task, 4, "missing", 13); err == nil {
		t.Fatal("a SHA was pinned without a claim")
	}
}
