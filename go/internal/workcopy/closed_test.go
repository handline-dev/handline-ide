package workcopy

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

// closedRig is a task with one copied claim, closed, and the rows a cleanup pass read of it.
func closedRig(t *testing.T) (*rig, []workrefs.Row) {
	t.Helper()
	r := newRig(t)
	sha := commit(t, r.main, "one")
	git(t, r.main, "update-ref", r.ref, sha)
	if err := workrefs.NoteCopied(r.db, r.task, r.claim, sha, r.main, 1); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done' WHERE id = ?", r.task)
	rows, err := workrefs.Closed(r.db)
	if err != nil || len(rows) != 1 {
		t.Fatalf("closed %+v: %v", rows, err)
	}
	return r, rows
}

func TestATaskReopenedBeforeCleanupKeepsItsCopy(t *testing.T) {
	r, stale := closedRig(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = NULL WHERE id = ?", r.task)
	sha := commit(t, r.main, "after reopen")
	git(t, r.main, "update-ref", r.ref, sha)
	if err := workrefs.NoteLocal(r.db, r.task, r.claim, sha, r.main, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := removeClosedTask(r.db, t.TempDir(), stale, time.Unix(3000, 0), nil); err != nil {
		t.Fatal(err)
	}
	if got := git(t, r.main, "rev-parse", r.ref); got != sha || r.heldSHA(t) != sha {
		t.Fatalf("ref %q, record %q, want %q", got, r.heldSHA(t), sha)
	}
}

func TestATaskReopenedDuringCleanupPullsItsWorkAgain(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.wt, "one")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, sha); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	sweep := func() {
		t.Helper()
		if err := p.Sweep(); err != nil {
			t.Fatal(err)
		}
		settle(t, p)
		if got := r.heldSHA(t); got != sha {
			t.Fatalf("held %q, want %q", got, sha)
		}
	}
	sweep()
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done' WHERE id = ?", r.task)
	// The reopen lands right after the record forgets, before the claim is marked removed.
	storetest.Exec(t, r.db, "CREATE TRIGGER reopen AFTER UPDATE OF edits ON task_refs BEGIN UPDATE tasks SET done_evidence = NULL; END")
	if err := RemoveClosed(r.db, p.Home, time.Unix(3000, 0), nil); err != nil {
		t.Fatal(err)
	}
	sweep()
	if got := git(t, r.main, "rev-parse", r.ref); got != sha {
		t.Fatalf("ref %q, want %q", got, sha)
	}
}

func TestATaskReopenedBeforeCleanupKeepsAnEarlierClaimsPin(t *testing.T) {
	r, _ := closedRig(t)
	sha := r.heldSHA(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = NULL WHERE id = ?", r.task)
	if err := workrefs.Close(r.db, r.task, r.claim, sha, 2); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteEdits(r.db, r.task, r.claim, sha); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1, done_evidence = 'done' WHERE id = ?", r.task)
	stale, err := workrefs.Closed(r.db)
	if err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = NULL WHERE id = ?", r.task)
	if _, err := removeClosedTask(r.db, t.TempDir(), stale, time.Unix(3000, 0), nil); err != nil {
		t.Fatal(err)
	}
	pin, owed, err := workrefs.PinOwed(r.db, r.task)
	if err != nil || !owed || pin.SHA != sha || pin.Edits != sha {
		t.Fatalf("pin %+v, owed %v: %v", pin, owed, err)
	}
}

func TestARefThatCouldNotBeRemovedIsRemovedByTheNextPass(t *testing.T) {
	r, _ := closedRig(t)
	lock := filepath.Join(r.main, ".git", r.ref+".lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := RemoveClosed(r.db, home, time.Unix(3000, 0), nil); err != nil {
		t.Fatal(err)
	}
	var removed bool
	const query = "SELECT removed_at IS NOT NULL FROM task_refs WHERE task = ?"
	if err := r.db.QueryRow(query, r.task).Scan(&removed); err != nil || removed {
		t.Fatalf("removed=%v: %v", removed, err)
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if err := RemoveClosed(r.db, home, time.Unix(3001, 0), nil); err != nil {
		t.Fatal(err)
	}
	if err := r.db.QueryRow(query, r.task).Scan(&removed); err != nil || !removed || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", r.ref).RC == 0 {
		t.Fatalf("removed=%v: %v", removed, err)
	}
}
