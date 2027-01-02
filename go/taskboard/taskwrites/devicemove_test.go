package taskwrites

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/addr"
)

const taskCurrent = true

func TestMovingAWorkingTaskQueuesOneResumeNotice(t *testing.T) {
	for _, scenario := range []struct {
		name                                string
		delivered, blocked, rollback, twice bool
		want                                int
	}{
		{name: "delivered", delivered: true, want: 1},
		{name: "undelivered"},
		{name: "blocked", delivered: true, blocked: true},
		{name: "two moves", delivered: true, twice: true, want: 1},
		{name: "rollback", delivered: true, rollback: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			home := t.TempDir()
			q := teamtest.Seed(t, home, "gp", "gp/worker")
			worker := teamtest.Key(t, home, "gp/worker")
			if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 1, 'old')", worker); err != nil {
				t.Fatal(err)
			}
			if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
				t.Fatal(err)
			}
			rid, err := db.AddRequest(q, db.NewRequest{Requester: "p1", Target: worker, Body: "work", Kind: "task"})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.LinkRequest(q, 1, rid); err != nil {
				t.Fatal(err)
			}
			if scenario.delivered {
				if _, err := db.MarkSent(q, db.RequestOp(rid), "", nil); err != nil {
					t.Fatal(err)
				}
			}
			if scenario.blocked {
				if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'blocker', ?, 'p1', 1)", worker); err != nil {
					t.Fatal(err)
				}
				if err := db.AddBlock(q, 1, 2); err != nil {
					t.Fatal(err)
				}
			}
			moves := []DeviceMove{{Task: 1, From: "old", To: "middle", Person: "p1", Holder: worker, At: 2}}
			if scenario.twice {
				moves = append(moves, DeviceMove{Task: 1, Claim: 1, From: "middle", To: "new", Person: "p1", Holder: worker, At: 3})
			}
			for _, move := range moves {
				tx, err := q.Begin()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, move); err != nil {
					_ = tx.Rollback()
					t.Fatal(err)
				}
				if scenario.rollback {
					err = tx.Rollback()
				} else {
					err = tx.Commit()
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			requests, err := db.TaskRequests(q, 1)
			if err != nil {
				t.Fatal(err)
			}
			var notices int
			for _, request := range requests {
				if request.Kind.String != "say" {
					continue
				}
				notices++
				if request.State != "queued" || request.DeliveredAt.Valid || request.Target != worker || !request.SendNow.Valid || request.Body != "T1 (work) moved to this device and is still yours: carry on with it." {
					t.Fatalf("notice: %+v", request)
				}
				var events int
				if err := q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'task_resume_notice' AND json_extract(payload, '$.request_id') = ? AND json_extract(payload, '$.task_id') = 1", request.ID).Scan(&events); err != nil || events != 1 {
					t.Fatalf("notice event %d: %v", events, err)
				}
			}
			if notices != scenario.want {
				t.Fatalf("notices = %d, want %d", notices, scenario.want)
			}
		})
	}
}

func TestDeviceMoveFromUnpinnedSessionCarriesTheClaim(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, 'p1', 1)", worker); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "copied", "folder", 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, From: "main", To: "other", Self: "main", FromSession: true, Person: "p1", Holder: worker, Edits: "edits-sha", At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	task, err := db.GetTask(q, 1)
	if err != nil || task.Device.String != "other" || task.DeviceBy.String != "p1" {
		t.Fatalf("moved task %+v: %v", task, err)
	}
	if moved, err := db.PersonMovedUnstarted(q, worker); err != nil || !moved {
		t.Fatalf("the moved task cannot pass the start limit: %v %v", moved, err)
	}
	_, _, sha, _, err := workrefs.Current(q, 1)
	if err != nil || sha != "copied" {
		t.Fatalf("copied claim %q: %v", sha, err)
	}
	pin, owed, err := workrefs.PinOwed(q, 1)
	if err != nil || !owed || pin.Edits != "edits-sha" || pin.EditsRef != workrefs.EditsRef(1, 0) {
		t.Fatalf("edits pin %+v, owed %v: %v", pin, owed, err)
	}
}

func TestDeviceMoveKeepsPreviousPinWhenTheSourceHasNotStartedTheTask(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", worker); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "previous", "folder", 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(q, 1, 0, "previous", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE tasks SET claim = 1 WHERE id = 1"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, Claim: 1, From: "old", To: "new", Person: "p1", Holder: worker, At: 4})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	_, _, sha, _, err := workrefs.Current(q, 1)
	if err != nil || sha != "previous" {
		t.Fatalf("pin %q, error %v", sha, err)
	}
}

func TestDeviceMoveKeepsTheCurrentClaimCopyBeforeTheNewHolderIsTold(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", worker); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "prior-holder", "folder", 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, From: "old", To: "new", Person: "p1", Holder: worker, At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	_, _, sha, _, err := workrefs.Current(q, 1)
	if err != nil || sha != "prior-holder" {
		t.Fatalf("pin %q: %v", sha, err)
	}
}

func dropForMove(tx *sql.Tx, agent, node string) error {
	_, err := tx.Exec("DELETE FROM node_sessions WHERE agent = ? AND node = ?", agent, node)
	return err
}

func TestDeviceMoveTransfersTheTaskWithoutDisturbingTheTaker(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	exec(t, q, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	seat, err := team.SeatFor(q, worker, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", worker); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(2, 'other', ?, 'p2', 0, 'elsewhere')", seat); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, seat, 2, taskCurrent); err != nil {
		t.Fatal(err)
	}
	exec(t, q, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_old', 'p1', 'old', 'hash', 1)",
		"INSERT INTO nodes(id, joined_at, device) VALUES('old', 1, 'dev_old')")
	if _, err := q.Exec("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'old', '%1', 0)", worker); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, err = workrefs.Current(q, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "commit", "folder", 1); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	tell := &fakeTeller{db: q}
	out, err := CommitDeviceMove(tx, tell, dropForMove, DeviceMove{Task: 1, From: "old", To: "new", Person: "p2", Holder: worker, Note: "Moved.", FromName: "Old machine", SourceOffline: true, At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if out.Holder != seat || out.Handover == nil {
		t.Fatalf("move: %+v", out)
	}
	claim, _, from, folder, err := workrefs.Current(q, 1)
	if err != nil || claim != 1 || from != "commit" || folder != "folder" {
		t.Fatalf("moved copy: claim %d, sha %q, folder %q, error %v", claim, from, folder, err)
	}
	var comment string
	if err := q.QueryRow("SELECT body FROM task_comments WHERE id = ?", out.Comment).Scan(&comment); err != nil || !strings.Contains(comment, "1970-01-01T00:00:01Z (commit); later commits stay on Old machine") {
		t.Fatalf("copy note: %q %v", comment, err)
	}
	if current, held, err := db.CurrentTask(q, seat); err != nil || !held || current != 2 {
		t.Fatalf("the taker's other task changed: %d %v %v", current, held, err)
	}
	if task, err := db.GetTask(q, 1); err != nil || task.Acting != seat {
		t.Fatalf("new holder: %+v %v", task, err)
	}
	if who, err := addr.TaskPerson(q, 1); err != nil || who != "p1" {
		t.Fatalf("the task's person changed: %q %v", who, err)
	}
	var count int
	if err := q.QueryRow("SELECT COUNT(*) FROM node_sessions WHERE agent = ?", worker).Scan(&count); err != nil || count != 0 {
		t.Fatalf("the old session was not fenced: %d %v", count, err)
	}
}

func TestSharedLanderKeepsItsSeatAndRunsAsTheTaker(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/lander")
	lander := teamtest.Key(t, home, "gp/lander")
	exec(t, q, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	workspace, _, err := team.WorkspaceID(q, "gp")
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(q, workspace, team.RuleLandBy, lander, "p1", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", lander); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, lander, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Close(q, lander, "old-session"); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	out, err := CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, From: "old", To: "new", Person: "p2", Holder: lander, Note: "Moved.", At: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var runAs, device string
	if err := q.QueryRow("SELECT run_as, device FROM tasks WHERE id = 1").Scan(&runAs, &device); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, lander)
	if err != nil || out.Holder != lander || runAs != "p2" || device != "new" || row.ResumeSession.Valid {
		t.Fatalf("move: %+v, run_as %q device %q, state %+v, err %v", out, runAs, device, row, err)
	}
	if who, err := addr.TaskPerson(q, 1); err != nil || who != "p1" {
		t.Fatalf("the task's person changed: %q %v", who, err)
	}
	stale, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = CommitDeviceMove(stale, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, From: "old", To: "third", Person: "p2", Holder: lander, At: 3})
	if err == nil {
		t.Fatal("a stale move was accepted")
	}
	if err := stale.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow("SELECT device FROM tasks WHERE id = 1").Scan(&device); err != nil || device != "new" {
		t.Fatalf("stale move changed device: %q %v", device, err)
	}
}

func TestMovingTwiceBeforeStartingKeepsTheCopiedCommit(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", worker); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, worker, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(q, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(q, 1, 0, "held", "folder", 1); err != nil {
		t.Fatal(err)
	}
	for _, move := range []DeviceMove{
		{Task: 1, Claim: 0, From: "old", To: "middle", Person: "p1", Holder: worker, Note: "Moved.", At: 2},
		{Task: 1, Claim: 1, From: "middle", To: "new", Person: "p1", Holder: worker, Note: "Moved again.", At: 3},
	} {
		tx, err := q.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, move); err != nil {
			_ = tx.Rollback()
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	claim, _, sha, folder, err := workrefs.Current(q, 1)
	if err != nil || claim != 2 || sha != "held" || folder != "folder" {
		t.Fatalf("second move: claim %d sha %q folder %q: %v", claim, sha, folder, err)
	}
}

func TestMoveRefusesAChangedHolderEvenWhenDeviceAndClaimMatch(t *testing.T) {
	home := t.TempDir()
	q := teamtest.Seed(t, home, "gp", "gp/worker", "gp/other")
	worker := teamtest.Key(t, home, "gp/worker")
	other := teamtest.Key(t, home, "gp/other")
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', ?, 'p1', 0, 'old')", other); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCurrentTask(q, other, 1, taskCurrent); err != nil {
		t.Fatal(err)
	}
	tx, err := q.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := CommitDeviceMove(tx, &fakeTeller{db: q}, dropForMove, DeviceMove{Task: 1, Holder: worker, From: "old", To: "new", Person: "p1"}); err == nil {
		t.Fatal("the move accepted a different holder")
	}
}
