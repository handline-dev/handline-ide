package taskwrites

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestDiscardedBlockerWaitsForTheReporterAndUnblockReturnsTheTask(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'blocker', 'manager', 'manager', 1, 'manager'), (2, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	teller := &fakeTeller{}
	r := call(t, mk("manager", teller), discardLine(1, 1, "not needed", "discard"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	blockers, err := db.TaskBlockers(q, 2)
	if err != nil || len(blockers) != 1 {
		t.Fatalf("blockers = %v, %v", blockers, err)
	}
	turns, err := db.Turns(q, 2)
	if err != nil || len(turns) != 1 || turns[0].Agent != "p1" || !strings.Contains(turns[0].Ask, "T2 waits on T1") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	var noticeCount int
	if err := q.QueryRow("SELECT COUNT(*) FROM requests WHERE target = 'p1' AND body LIKE 'T2 waits on T1%'").Scan(&noticeCount); err != nil || noticeCount != 0 {
		t.Fatalf("person notices = %d, %v", noticeCount, err)
	}
	edit := `{"jsonrpc":"2.0","id":2,"method":"task.edit","params":{"task":2,"unblock":1,"request_id":"unblock"}}`
	r = call(t, mk("", teller), edit)
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	blockers, err = db.TaskBlockers(q, 2)
	if err != nil || len(blockers) != 0 {
		t.Fatalf("blockers after unblock = %v, %v", blockers, err)
	}
	turns, err = db.Turns(q, 2)
	if err != nil || len(turns) != 0 {
		t.Fatalf("turns after unblock = %+v, %v", turns, err)
	}
}

func TestBatchDiscardAsksOnceAboutEveryDiscardedBlocker(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'manager', 'manager', 1, 'manager'), (2, 'second', 'other', 'other', 1, 'other'), (3, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (3, 2, 1)")
	teller := &fakeTeller{}
	r := call(t, mk("", teller), `{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"tasks":[1,2],"reason":"no longer needed","request_id":"batch"}}`)
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	turns, err := db.Turns(q, 3)
	if err != nil || len(turns) != 1 || !strings.Contains(turns[0].Ask, "T1") || !strings.Contains(turns[0].Ask, "T2") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	blockers, err := db.TaskBlockers(q, 3)
	if err != nil || len(blockers) != 2 {
		t.Fatalf("blockers = %+v, %v", blockers, err)
	}
}

func TestBatchDiscardSendsOneNoticeToTheAgentReporter(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'manager', 'manager', 1, 'manager'), (2, 'second', 'other', 'other', 1, 'other'), (3, 'dependent', 'worker', 'manager', 1, 'manager')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (3, 2, 1)")
	r := call(t, mk("", &fakeTeller{}), `{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"tasks":[1,2],"reason":"not needed","request_id":"batch"}}`)
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	var body string
	var count int
	if err := qrow(q, "SELECT COUNT(*), COALESCE(MAX(body), '') FROM requests WHERE target = 'manager' AND body LIKE 'T3 waits on%'").Scan(&count, &body); err != nil {
		t.Fatal(err)
	}
	if count != 1 || !strings.Contains(body, "T1") || !strings.Contains(body, "T2") {
		t.Fatalf("notices = %d, %q", count, body)
	}
}

func TestLaterDiscardUpdatesThePersonsExistingHold(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'manager', 'manager', 1, 'manager'), (2, 'second', 'other', 'other', 1, 'other'), (3, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (3, 2, 1)")
	teller := &fakeTeller{}
	for _, line := range []string{discardLine(1, 1, "first gone", "one"), discardLine(2, 2, "second gone", "two")} {
		r := call(t, mk("", teller), line)
		if r[0]["error"] != nil {
			t.Fatal(r[0])
		}
	}
	turns, err := db.Turns(q, 3)
	if err != nil || len(turns) != 1 || !strings.Contains(turns[0].Ask, "T1") || !strings.Contains(turns[0].Ask, "T2") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
}

func TestLaterDiscardUpdatesThePersonsHoldBelowAnotherTurn(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'manager', 'manager', 1, 'manager'), (2, 'second', 'other', 'other', 1, 'other'), (3, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (3, 2, 1)")
	teller := &fakeTeller{}
	r := call(t, mk("", teller), discardLine(1, 1, "first gone", "one"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	if err := db.PushTurn(q, 3, db.Turn{Agent: keyOf(q, "other"), By: "p1", Since: 2}); err != nil {
		t.Fatal(err)
	}
	r = call(t, mk("", teller), discardLine(2, 2, "second gone", "two"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	turns, err := db.Turns(q, 3)
	if err != nil || len(turns) != 2 || !strings.Contains(turns[0].Ask, "T1") || !strings.Contains(turns[0].Ask, "T2") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
}

func TestLaterDiscardUpdatesACommentBackedHold(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'first', 'manager', 'manager', 1, 'manager'), (2, 'second', 'other', 'other', 1, 'other'), (3, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 1, 1), (3, 2, 1)")
	teller := &fakeTeller{}
	r := call(t, mk("", teller), discardLine(1, 1, "first gone", "one"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	comment, err := db.AddComment(q, 3, "p1", "Please decide this question")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ReaskTopTurn(q, 3, "p1", "", comment); err != nil {
		t.Fatal(err)
	}
	r = call(t, mk("", teller), discardLine(2, 2, "second gone", "two"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	turns, err := db.Turns(q, 3)
	if err != nil || len(turns) != 1 || !strings.Contains(turns[0].Ask, "Please decide this question") || !strings.Contains(turns[0].Ask, "T2") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
}

func TestReporterAlreadyInTheTurnStackIsNotAddedAgain(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'blocker', 'other', 'other', 1, 'other'), (2, 'dependent', 'worker', 'manager', 1, 'manager')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	manager, other := keyOf(q, "manager"), keyOf(q, "other")
	if err := db.PushTurn(q, 2, db.Turn{Agent: manager, By: keyOf(q, "worker"), Since: 1}); err != nil {
		t.Fatal(err)
	}
	if err := db.PushTurn(q, 2, db.Turn{Agent: other, By: manager, Since: 2}); err != nil {
		t.Fatal(err)
	}
	r := call(t, mk("", &fakeTeller{}), discardLine(1, 1, "not needed", "discard"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	turns, err := db.Turns(q, 2)
	if err != nil || len(turns) != 2 {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	var notices int
	if err := qrow(q, "SELECT COUNT(*) FROM requests WHERE target = 'manager' AND body LIKE 'T2 waits on T1%'").Scan(&notices); err != nil || notices != 1 {
		t.Fatalf("notices = %d, %v", notices, err)
	}
}

func TestPersonWithAnExistingTurnSeesTheDiscard(t *testing.T) {
	q, mk := discardEnv(t)
	exec(t, q,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'blocker', 'other', 'other', 1, 'other'), (2, 'dependent', 'worker', 'p1', 1, 'p1')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	if err := db.PushTurn(q, 2, db.Turn{Agent: "p1", By: keyOf(q, "worker"), Ask: "Earlier question", Since: 1}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetTurnFrom(q, 2, 4102444800); err != nil {
		t.Fatal(err)
	}
	r := call(t, mk("", &fakeTeller{}), discardLine(1, 1, "not needed", "discard"))
	if r[0]["error"] != nil {
		t.Fatal(r[0])
	}
	turns, err := db.Turns(q, 2)
	if err != nil || len(turns) != 1 || !strings.Contains(turns[0].Ask, "Earlier question") || !strings.Contains(turns[0].Ask, "T1") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	var deferred int
	if err := q.QueryRow("SELECT COUNT(*) FROM task_turns WHERE task_id = 2 AND from_at IS NOT NULL").Scan(&deferred); err != nil || deferred != 0 {
		t.Fatalf("deferred = %d, %v", deferred, err)
	}
}
