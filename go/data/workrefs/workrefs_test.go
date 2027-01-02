package workrefs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/kit/store"
)

func open(t *testing.T) db.Q {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	return d
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func seedTask(t *testing.T, q db.Q, owner, opener string) int64 {
	t.Helper()
	tid, err := db.NewTask(q, "work", owner, opener, 0, db.DefaultPriority, "", 0, "")
	ok(t, err)
	return tid
}

func TestPreviousPinIncludesAnUnavailableCopy(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "agent", "opener")
	_, err := q.Exec("UPDATE tasks SET claim = 2 WHERE id = ?", task)
	ok(t, err)
	_, err = q.Exec("INSERT INTO task_refs(task, claim, ref, sha, folder, closed_at) VALUES(?, 0, 'first', 'held', '/repo', 1), (?, 1, 'second', 'missing', '', 2)", task, task)
	ok(t, err)
	held, err := Previous(q, task, 2)
	if err != nil || held.SHA != "held" {
		t.Fatalf("held copy = %+v: %v", held, err)
	}
	pin, err := PreviousPin(q, task, 2)
	if err != nil || pin.SHA != "missing" || pin.Folder != "" {
		t.Fatalf("latest pin = %+v: %v", pin, err)
	}
}

func TestSessionClaimsIdentifyTheSessionAndSurviveMoves(t *testing.T) {
	q := open(t)
	first := seedTask(t, q, "a", "x")
	second := seedTask(t, q, "a", "x")
	ok(t, nodesessions.SetClaim(q, "one", "n", "a", first, 0))
	ok(t, nodesessions.SetClaim(q, "two", "n", "a", second, 0))
	_, err := q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", first)
	ok(t, err)
	task, claim, found, err := nodesessions.Claim(q, "one", "n", "a")
	if err != nil || !found || task != first || claim != 0 {
		t.Fatalf("moved claim: %d %d %v %v", task, claim, found, err)
	}
	for _, session := range []string{"", "missing"} {
		_, _, found, err = nodesessions.Claim(q, session, "n", "a")
		if err != nil || found {
			t.Fatalf("unknown session: %v %v", found, err)
		}
	}
	_, _, found, err = nodesessions.Claim(q, "two", "other", "a")
	if err != nil || found {
		t.Fatalf("wrong node: %v %v", found, err)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'done' WHERE id = ?", first)
	ok(t, err)
	_, _, found, err = nodesessions.Claim(q, "one", "n", "a")
	if err != nil || found {
		t.Fatalf("ended task: %v %v", found, err)
	}
	ok(t, nodesessions.ClearEnded(q))
	var count int
	ok(t, q.QueryRow("SELECT COUNT(*) FROM session_claims WHERE session = 'one'").Scan(&count))
	if count != 0 {
		t.Fatal("ended claim remained")
	}
}

func TestWorkRefsPinTheMovedClaimAndIgnoreLateCopies(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	claim, ref, from, dir, err := Current(q, task)
	ok(t, err)
	if claim != 0 || !strings.HasPrefix(ref, Prefix) || from != "" || dir != "" {
		t.Fatalf("first claim: %d %q %q %q", claim, ref, from, dir)
	}
	_, same, _, _, err := Current(q, task)
	ok(t, err)
	if same != ref {
		t.Fatal("the same claim changed ref")
	}
	ok(t, NoteCopied(q, task, claim, "before", "/repo", 10))
	ok(t, Close(q, task, claim, "pinned", 11))
	_, err = q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task)
	ok(t, err)
	ok(t, NoteCopied(q, task, claim, "late", "/repo", 12))
	next, nextRef, from, dir, err := Current(q, task)
	ok(t, err)
	if next != 1 || nextRef == ref || from != "pinned" || dir != "/repo" {
		t.Fatalf("next claim: %d %q from %q in %q", next, nextRef, from, dir)
	}
	ok(t, Close(q, task, 1, "", 13))
	_, err = q.Exec("UPDATE tasks SET claim = 2 WHERE id = ?", task)
	ok(t, err)
	_, _, from, _, err = Current(q, task)
	ok(t, err)
	if from != "pinned" {
		t.Fatalf("a second move lost the first pin: %q", from)
	}
	if err = Close(q, task, 4, "missing", 13); err == nil {
		t.Fatal("a SHA was pinned without a claim")
	}
}

func TestWorkCopiesArePendingUntilHeldAndGoWithTheTask(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	claim, ref, _, _, err := Current(q, task)
	ok(t, err)
	ok(t, NoteReported(q, task, claim, "n1", "a1", "/runner/repo", "aaa"))
	current, err := CurrentRow(q, task)
	if err != nil || current.Claim != claim || current.Ref != ref || current.ReportedDir != "/runner/repo" || current.ReportedSHA != "aaa" {
		t.Fatalf("current copy: %+v %v", current, err)
	}
	pending, err := Pending(q)
	ok(t, err)
	if len(pending) != 1 || pending[0].Ref != ref || pending[0].ReportedSHA != "aaa" || pending[0].ReportedNode != "n1" || pending[0].ReportedAgent != "a1" || pending[0].ReportedDir != "/runner/repo" {
		t.Fatalf("pending: %+v", pending)
	}
	ok(t, NoteCopied(q, task, claim, "aaa", "/repo", 5))
	if pending, err = Pending(q); err != nil || len(pending) != 0 {
		t.Fatalf("a held report is still pending: %+v %v", pending, err)
	}
	held, err := Held(q)
	ok(t, err)
	if len(held) != 1 || held[0].SHA != "aaa" || held[0].Folder != "/repo" {
		t.Fatalf("held: %+v", held)
	}
	if closed, err := Closed(q); err != nil || len(closed) != 0 {
		t.Fatalf("an open task's ref is to go: %+v %v", closed, err)
	}
	_, err = q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", task)
	ok(t, err)
	closed, err := Closed(q)
	ok(t, err)
	if len(closed) != 1 || closed[0].Ref != ref {
		t.Fatalf("closed: %+v", closed)
	}
	if held, err = Held(q); err != nil || len(held) != 0 {
		t.Fatalf("a closed task's ref is still held: %+v %v", held, err)
	}
	if forgot, err := ForgetClosed(q, task); err != nil || !forgot {
		t.Fatalf("the closed task was not forgotten: %v %v", forgot, err)
	}
	ok(t, MarkRemoved(q, task, claim, "/repo", 9))
	if closed, err = Closed(q); err != nil || len(closed) != 0 {
		t.Fatalf("a removed ref is listed again: %+v %v", closed, err)
	}
	ok(t, NoteReported(q, task, claim, "n1", "a1", "/runner/repo", "bbb")) // a late report of a closed task
	if pending, err = Pending(q); err != nil || len(pending) != 0 {
		t.Fatalf("a closed task is pending: %+v %v", pending, err)
	}
}

func TestClaimsFromBeforeTheCopyRecordKeepTheirPinAndAreNotHeldUntilCopied(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	// a claim as the old pushed-branch code left it: a random ref name, a pinned sha, no folder
	_, err := q.Exec("INSERT INTO task_refs(task, claim, ref, sha, closed_at) VALUES (?, 0, 'refs/handline/abc123', 'oldpin', 5)", task)
	ok(t, err)
	_, err = q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task)
	ok(t, err)
	_, err = q.Exec("INSERT INTO task_refs(task, claim, ref, sha) VALUES (?, 1, 'refs/handline/def456', 'openpin')", task)
	ok(t, err)
	script, err := os.ReadFile("../../kit/store/migrations/0267_task_refs_old_names.sql")
	ok(t, err)
	_, err = q.Exec(string(script))
	ok(t, err)
	_, ref, from, _, err := Current(q, task)
	ok(t, err)
	if !strings.HasPrefix(ref, Prefix) || from != "oldpin" {
		t.Fatalf("current claim: ref %q, earlier pin %q", ref, from)
	}
	held, err := Held(q)
	ok(t, err)
	if len(held) != 0 {
		t.Fatalf("a claim no repository here holds is listed: %+v", held)
	}
	ok(t, NoteReported(q, task, 1, "n1", "a1", "/runner/repo", "openpin"))
	pending, err := Pending(q)
	if err != nil || len(pending) != 1 || pending[0].Claim != 1 {
		t.Fatalf("an unchanged report of a claim with no copy here is not pending: %+v %v", pending, err)
	}
	ok(t, NoteCopied(q, task, 1, "openpin", "/repo", 9))
	if pending, err = Pending(q); err != nil || len(pending) != 0 {
		t.Fatalf("pending after the copy: %+v %v", pending, err)
	}
	ok(t, NoteCopied(q, task, 1, "newsha", "/repo", 9))
	if held, err = Held(q); err != nil || len(held) != 1 || !strings.HasPrefix(held[0].Ref, Prefix) {
		t.Fatalf("held after the copy: %+v %v", held, err)
	}
}

func TestAPinIsOwedUntilTheStartThatKeepsItAndASecondMoveKeepsTheFirstClaimsPin(t *testing.T) {
	q := open(t)
	task := seedTask(t, q, "a", "x")
	_, firstRef, _, _, err := Current(q, task)
	ok(t, err)
	if _, owed, err := PinOwed(q, task); err != nil || owed {
		t.Fatalf("the first claim owes no pin: %v %v", owed, err)
	}
	ok(t, NoteCopied(q, task, 0, "pinned", "/repo", 10))
	ok(t, Close(q, task, 0, "pinned", 11))
	ok(t, NoteEdits(q, task, 0, "snapshot"))
	_, err = q.Exec("UPDATE tasks SET claim = 1 WHERE id = ?", task)
	ok(t, err)
	pin, owed, err := PinOwed(q, task)
	if err != nil || !owed || pin.SHA != "pinned" || pin.Edits != "snapshot" || pin.EditsRef != EditsRef(task, 0) || pin.Ref != firstRef || pin.Folder != "/repo" || pin.Claim != 1 {
		t.Fatalf("pin = %+v owed %v: %v", pin, owed, err)
	}
	// moved again before the first start: claim 1 holds nothing, so claim 0's pin still stands
	ok(t, Close(q, task, 1, "", 12))
	_, err = q.Exec("UPDATE tasks SET claim = 2 WHERE id = ?", task)
	ok(t, err)
	if pin, owed, err = PinOwed(q, task); err != nil || !owed || pin.SHA != "pinned" || pin.Edits != "snapshot" || pin.Ref != firstRef || pin.Claim != 2 {
		t.Fatalf("second move: %+v owed %v: %v", pin, owed, err)
	}
	// A report before the new claim starts must not make its pin disappear.
	ok(t, NoteReported(q, task, 2, "node", "a1", "/runner/repo", "pinned"))
	if _, owed, err = PinOwed(q, task); err != nil || !owed {
		t.Fatalf("a premature report removed the pin: %v %v", owed, err)
	}
	_, err = q.Exec("UPDATE task_refs SET started_at = 13 WHERE task = ? AND claim = 2", task)
	ok(t, err)
	if _, owed, err = PinOwed(q, task); err != nil || owed {
		t.Fatalf("owed again after the start: %v %v", owed, err)
	}
}

func TestReleasePinsTheHeldCopyForTheNextClaim(t *testing.T) {
	for _, held := range []string{"copied", ""} {
		q := open(t)
		task := seedTask(t, q, "a", "x")
		ok(t, db.SetTaskDevice(q, task, "box"))
		_, _, _, _, err := Current(q, task)
		ok(t, err)
		if held != "" {
			ok(t, NoteCopied(q, task, 0, held, "/repo", 10))
		}
		ok(t, Release(q, task, "other", 11))
		if db.TaskDevice(q, task) != "box" {
			t.Fatal("another machine's release leaves it")
		}
		ok(t, Release(q, task, "box", 11))
		pin, owed, err := PinOwed(q, task)
		ok(t, err)
		if db.TaskDevice(q, task) != "" || owed != (held != "") || pin.SHA != held {
			t.Fatalf("held %q: device %q, pin %+v owed %v", held, db.TaskDevice(q, task), pin, owed)
		}
	}
}
