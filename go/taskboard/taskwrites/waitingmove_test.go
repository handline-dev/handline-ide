package taskwrites

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
)

func TestWaitingMoveCarriesTheRecordedCommitWithoutMovingTheWorkingAgent(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'current', ?, 'p1', 1, 'p1', 'old'), (2, 'waiting', ?, 'p1', 2, 'p1', 'old')", worker, worker); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 2); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 2, 0, "recorded", "folder", 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	out, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 2, From: "old", To: "new", Person: "p1", Holder: worker, At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if current, _, err := db.CurrentTask(q, worker); err != nil || current != 1 {
		t.Fatalf("working agent current %d: %v", current, err)
	}
	task, err := db.GetTask(q, 2)
	if err != nil || task.Acting != out.Holder || task.Device.String != "new" || task.DeviceBy.String != "p1" || out.Holder == worker {
		t.Fatalf("moved task %+v, output %+v: %v", task, out, err)
	}
	pin, owed, err := workrefs.PinOwed(q, 2)
	if err != nil || !owed || pin.SHA != "recorded" {
		t.Fatalf("pin %+v, owed %v: %v", pin, owed, err)
	}
}

func TestWaitingMoveKeepsAnUnstartedHelperAndRefusesOnceStarted(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	helper, err := team.NewSeat(q, worker, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'waiting', ?, 'p1', 1, 'p1')", helper); err != nil {
		t.Fatal(err)
	}
	const current = true
	if err := db.SetCurrentTask(q, helper, 1, current); err != nil {
		t.Fatal(err)
	}
	if err := team.SetHiredFor(q, helper, 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	out, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, To: "new", Person: "p1", Holder: helper, At: 2, WaitingCurrent: true})
	if err != nil || out.Holder != helper {
		t.Fatalf("move: %+v %v", out, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Start(q, 1, 1, helper, 3); err != nil {
		t.Fatal(err)
	}
	tx, err = q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, Claim: 1, From: "new", To: "other", Person: "p1", Holder: helper, At: 4, WaitingCurrent: true}); err == nil {
		t.Fatal("a started helper moved as a waiting one")
	}
}

func TestWaitingMoveWithNoCommitStartsFreshWithoutANote(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'waiting', ?, 'p1', 1, 'p1')", worker); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	out, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, To: "new", Person: "p1", Holder: worker, At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, owed, err := workrefs.PinOwed(q, 1); err != nil || owed || out.Comment != 0 {
		t.Fatalf("fresh task: owed %v, comment %d, err %v", owed, out.Comment, err)
	}
}

func TestWaitingMoveRefusesAReportThatArrivedAfterTheCopy(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'waiting', ?, 'p1', 1, 'p1', 'old')", worker); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "copied", "folder", 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(q, 1, 0, "old", worker, "folder", "newer"); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, From: "old", To: "new", Person: "p1", Holder: worker, At: 2}); err == nil {
		t.Fatal("a newer report was not checked")
	}
}

func TestWaitingMoveRejectsAnotherPersonInsideTheTransaction(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'waiting', ?, 'p1', 1, 'p1', 'old')", worker); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, From: "old", To: "new", Person: "p2", Holder: worker, At: 2, SourceOffline: true}); err == nil {
		t.Fatal("another person sent the waiting task")
	}
}

func TestHandoffEndsTakeoverBeforeWaitingSend(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker", "gp/lander")
	worker := teamtest.Key(t, home, "gp/worker")
	lander := teamtest.Key(t, home, "gp/lander")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, run_as) VALUES(1, 'work', ?, 'p1', 1, 'p1', 'p2')", lander); err != nil {
		t.Fatal(err)
	}
	seat, _, err := handoffSeat(q, worker, 1, []string{worker})
	if err != nil {
		t.Fatal(err)
	}
	_, personSeat, err := team.FindSeat(q, worker, "p1")
	if err != nil || personSeat != seat || seat != worker {
		t.Fatalf("handoff seat %q, person's seat %q: %v", seat, personSeat, err)
	}
	if err := db.EditTask(q, 1, lander, db.TaskEdit{Owner: &seat}); err != nil {
		t.Fatal(err)
	}
	task, err := db.GetTask(q, 1)
	if err != nil || task.RunAs.Valid || task.Owner != seat {
		t.Fatalf("handoff: %+v, %v", task, err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, To: "new", Person: "p2", Holder: seat, At: 2}); err == nil {
		t.Fatal("former taker sent the task")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	tx, err = q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CommitWaitingDeviceMove(tx, &fakeTeller{db: q}, DeviceMove{Task: 1, To: "new", Person: "p1", Holder: seat, At: 2}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestHandoffEndsTakeoverOnMembersSeat(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker", "gp/lander")
	worker := teamtest.Key(t, home, "gp/worker")
	lander := teamtest.Key(t, home, "gp/lander")
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, run_as) VALUES(1, 'work', ?, 'p2', 1, 'p2', 'p1')", lander); err != nil {
		t.Fatal(err)
	}
	seat, _, err := handoffSeat(q, worker, 1, []string{worker})
	if err != nil {
		t.Fatal(err)
	}
	_, memberSeat, err := team.FindSeat(q, worker, "p2")
	if err != nil || seat != memberSeat || seat == worker {
		t.Fatalf("handoff seat %q, member seat %q: %v", seat, memberSeat, err)
	}
	if err := db.EditTask(q, 1, lander, db.TaskEdit{Owner: &seat}); err != nil {
		t.Fatal(err)
	}
	task, err := db.GetTask(q, 1)
	if err != nil || task.RunAs.Valid || task.Owner != memberSeat || task.Device.Valid || task.DeviceBy.Valid {
		t.Fatalf("handoff: %+v, %v", task, err)
	}
}

func TestOfflineUnstartedHelperCanBeTakenOverOnThePersonsSeat(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)"); err != nil {
		t.Fatal(err)
	}
	helper, err := team.NewSeat(q, worker, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, device) VALUES(1, 'work', ?, 'p1', 1, 'p1', 'old')", helper); err != nil {
		t.Fatal(err)
	}
	if err := team.SetHiredFor(q, helper, 1); err != nil {
		t.Fatal(err)
	}
	const current = true
	if err := db.SetCurrentTask(q, helper, 1, current); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	out, err := CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, From: "old", To: "new", Person: "p2", Holder: helper, SourceOffline: true, At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	_, seat, err := team.FindSeat(q, worker, "p2")
	if err != nil || seat == "" || out.Holder != seat {
		t.Fatalf("takeover holder %q, seat %q: %v", out.Holder, seat, err)
	}
}
