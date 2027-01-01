package taskwrites

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

func TestEscalateStoppedAtThirtyMinutes(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker")
	worker := teamtest.Key(t, home, "crew/worker")
	lead := teamtest.Key(t, home, "crew")
	_, err := database.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'work', ?, ?, 1, 1)", worker, lead)
	if err != nil {
		t.Fatal(err)
	}
	check := func(q db.Q, _ string, _ int64) (*db.Task, int64, int64, error) {
		task, err := db.GetTask(q, 1)
		if err != nil || task.Acting != worker {
			return nil, 0, 0, err
		}
		return task, 4, 1000, nil
	}
	teller := &fakeTeller{db: database}
	for _, tt := range []struct {
		now  int64
		want bool
	}{{2799, false}, {2800, true}, {2801, false}} {
		got, err := EscalateStopped(database, home, teller, worker, tt.now, check)
		if err != nil || got != tt.want {
			t.Fatalf("at %d: got %v, %v; want %v", tt.now, got, err, tt.want)
		}
	}
	turns, err := db.Turns(database, 1)
	if err != nil || len(turns) != 1 || turns[0].Agent != lead || turns[0].By != "daemon" {
		t.Fatalf("turns: %+v, %v", turns, err)
	}
	if _, err := database.Exec("UPDATE task_turns SET since = ? WHERE task_id = 1", db.Now()-1800); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at, queued_by) VALUES(2, 'recent', ?, ?, 1, 1, ?), (3, 'blocked', ?, ?, 1, 1, ?), (4, 'offline', ?, ?, 1, 1, ?)", worker, lead, lead, worker, lead, lead, worker, lead, lead); err != nil {
		t.Fatal(err)
	}
	for _, turn := range []struct{ task, since int64 }{{2, db.Now()}, {3, db.Now() - 1800}, {4, db.Now() - 1800}} {
		if err := db.PushTurn(database, turn.task, db.Turn{Agent: lead, By: "daemon", Evidence: db.StoppedTurnPrefix + worker, Since: turn.since}); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.AddBlock(database, 3, 2); err != nil {
		t.Fatal(err)
	}
	excluded := map[int64]bool{4: true}
	if err := ReturnStoppedTurns(database, home, teller, worker, "p1", excluded); err != nil {
		t.Fatal(err)
	}
	if err := ReturnStoppedTurns(database, home, teller, worker, "p1", excluded); err != nil {
		t.Fatal(err)
	}
	turns, err = db.Turns(database, 1)
	if err != nil || len(turns) != 0 || len(teller.handed) != 2 {
		t.Fatalf("restart should return the task once: turns %+v, handed %+v, err %v", turns, teller.handed, err)
	}
	for _, tid := range []int64{2, 3, 4} {
		turns, err := db.Turns(database, tid)
		if err != nil || len(turns) != 1 {
			t.Fatalf("recent or blocked contact turn was removed: %d %+v %v", tid, turns, err)
		}
	}
}

func TestEscalateStoppedAfterThreeReminders(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker")
	worker := teamtest.Key(t, home, "crew/worker")
	lead := teamtest.Key(t, home, "crew")
	_, err := database.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'work', ?, ?, 1, 1)", worker, lead)
	if err != nil {
		t.Fatal(err)
	}
	chase := db.NudgeChase(worker, 1, 4)
	for i := int64(0); i < 3; i++ {
		if _, _, err := db.CountTry(database, chase, "idle", 100+i); err != nil {
			t.Fatal(err)
		}
	}
	check := func(q db.Q, _ string, _ int64) (*db.Task, int64, int64, error) {
		task, err := db.GetTask(q, 1)
		return task, 4, 1000, err
	}
	teller := &fakeTeller{db: database}
	if got, err := EscalateStopped(database, home, teller, worker, 1599, check); err != nil || got {
		t.Fatalf("before next reminder: %v %v", got, err)
	}
	if got, err := EscalateStopped(database, home, teller, worker, 1600, check); err != nil || !got {
		t.Fatalf("at next reminder: %v %v", got, err)
	}
}

func TestHandingOnAStoppedTurnRemovesTheRestartDecision(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/other")
	worker := teamtest.Key(t, home, "crew/worker")
	lead := teamtest.Key(t, home, "crew")
	other := teamtest.Key(t, home, "crew/other")
	_, err := database.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(1, 'work', ?, ?, 1, 1)", worker, lead)
	if err != nil {
		t.Fatal(err)
	}
	check := func(q db.Q, _ string, _ int64) (*db.Task, int64, int64, error) {
		task, err := db.GetTask(q, 1)
		return task, 4, 1000, err
	}
	teller := &fakeTeller{db: database}
	if _, err := EscalateStopped(database, home, teller, worker, 2800, check); err != nil {
		t.Fatal(err)
	}
	if err := HandOffAsDaemon(database, home, teller, 1, other, "continue"); err != nil {
		t.Fatal(err)
	}
	ids, err := db.StoppedTurnTasks(database, worker)
	if err != nil || len(ids) != 0 {
		t.Fatalf("restart decision survived handoff: %v %v", ids, err)
	}
}
