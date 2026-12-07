package taskwrites

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestDiscardIsTheAskersAndTellsTheOwnerAndFreesWhatWaitedOnIt(t *testing.T) {
	t.Parallel()
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	home := t.TempDir()
	teamtest.Seed(t, home, "worker", "manager", "other")
	homes.Store(db, home)
	for _, q := range []string{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'worker', 'manager', 1), (2, 'u', 'other', 'other', 1), (3, 'child', 'worker', 'worker', 1)",
		"UPDATE tasks SET parent_task = 1 WHERE id = 3",
		"UPDATE tasks SET queued_by = 'other' WHERE id = 2", // queued: a draft is told nothing
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)",
	} {
		if _, err := db.Exec(keyed(db, q)); err != nil {
			t.Fatal(err)
		}
	}
	mk := func(agent string) *rpc.Server { return rigServer(t, db, home, agent, nil) }
	line := func(id int, task int, reason, rid string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.discard","params":{"task":%d,"reason":%q,"request_id":%q}}`, id, task, reason, rid)
	}
	if r := call(t, mk("other"), line(2, 1, "x", "o1")); r[0]["error"] == nil {
		t.Fatalf("only the asker or the founder discards: %v", r[0])
	}
	if r := call(t, mk("manager"), line(2, 1, "x", "m1")); r[0]["error"] == nil {
		t.Fatalf("an open child refuses: %v", r[0])
	}
	db.Exec(keyed(db, "UPDATE tasks SET done_evidence = 'x', done_at = 2 WHERE id = 3"))
	r := call(t, mk("manager"), line(2, 1, "not needed", "m2"), line(3, 1, "again", "m3"))
	if r[0]["result"].(map[string]any)["said"] != "task T1 discarded by manager: not needed" || r[1]["error"] == nil {
		t.Fatalf("%v %v", r[0], r[1])
	}
	var n int
	db.QueryRow(keyed(db, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND discarded_by = 'manager' AND discard_reason = 'not needed'")).Scan(&n)
	if n != 1 {
		t.Fatal("task 1 is not recorded as discarded")
	}
	var body, target string
	var notice int
	db.QueryRow(keyed(db, "SELECT body, target, COALESCE(notice, 0) FROM requests WHERE requester = 'sys' AND body LIKE 'T1 discarded%'")).Scan(&body, &target, &notice)
	if named(db, body) != "T1 discarded by manager: not needed" || named(db, target) != "worker" || notice != 1 {
		t.Fatalf("the owner is told: %q %q %d", body, target, notice)
	}
	db.QueryRow(keyed(db, "SELECT COUNT(*) FROM requests WHERE requester = 'sys' AND target = 'other' AND body LIKE 'task T2 is unblocked - T1%'")).Scan(&n)
	var blocks int
	db.QueryRow(keyed(db, "SELECT COUNT(*) FROM task_blocks")).Scan(&blocks)
	if n != 1 || blocks != 0 {
		t.Fatalf("T2 is told it is unblocked once and the block is gone: %d %d", n, blocks)
	}
	// chat.transcript draws this event as T2's card: the closer is its agent and closed_task the blocker.
	db.QueryRow(keyed(db, "SELECT COUNT(*) FROM events WHERE kind = 'task_unblocked' AND agent = 'manager' AND json_extract(payload, '$.task_id') = 2 AND json_extract(payload, '$.closed_task') = 1")).Scan(&n)
	if n != 1 {
		t.Fatalf("task_unblocked event: %d", n)
	}
	w := call(t, mk("worker"), `{"jsonrpc":"2.0","id":2,"method":"task.withdraw","params":{"task":2,"request_id":"w1"}}`)
	if w[0]["error"] == nil {
		t.Fatalf("only a task's opener or the founder withdraws it: %v", w[0])
	}
}

func discardEnv(t *testing.T) (*sql.DB, func(agent string, tell ...Teller) *rpc.Server) {
	t.Helper()
	db, _, mk := discardEnvHome(t)
	return db, mk
}

// discardEnvHome is discardEnv with the team's home directory too.
func discardEnvHome(t *testing.T) (*sql.DB, string, func(agent string, tell ...Teller) *rpc.Server) {
	t.Helper()
	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	home := t.TempDir()
	teamtest.Seed(t, home, "gp", "worker", "other", "manager")
	// crew/asker and crew/mate share a workspace and lead none; ops/hand is an agent of another workspace, not its lead.
	teamtest.Seed(t, home, "crew/asker", "crew/mate", "ops/hand")
	homes.Store(db, home)
	return db, home, func(agent string, tell ...Teller) *rpc.Server {
		s := rpc.NewServer(auth{as(t, home, agent)}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = db
		s.Names = teamtest.DB(t, home)
		var teller Teller
		if len(tell) > 0 {
			teller = tell[0]
			if f, ok := teller.(*fakeTeller); ok {
				f.db = db
			}
		}
		Register(s, home, teller, nil)
		return s
	}
}

func exec(t *testing.T, db *sql.DB, qs ...string) {
	t.Helper()
	for _, q := range qs {
		if _, err := db.Exec(keyed(db, q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func count(t *testing.T, db *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(keyed(db, q)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func wantCounts(t *testing.T, db *sql.DB, want map[string]int) {
	t.Helper()
	for q, n := range want {
		if got := count(t, db, q); got != n {
			t.Errorf("%s: %d, want %d", q, got, n)
		}
	}
}

func discardLine(id, task int, reason, rid string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"task.discard","params":{"task":%d,"reason":%q,"request_id":%q}}`, id, task, reason, rid)
}

func TestTheFoundersDiscardMovesChildrenUpAndDropsItsOwnWaits(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(10, 'gp', 'gp', 'manager', 1), (11, 'mid', 'worker', 'manager', 1), (12, 'kid', 'other', 'other', 1), (13, 'dep', 'worker', 'worker', 1)",
		"UPDATE tasks SET parent_task = 10 WHERE id = 11",
		"UPDATE tasks SET parent_task = 11 WHERE id = 12",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(11, 12, 1), (11, 13, 1)")
	if r := call(t, mk("manager"), discardLine(2, 11, "x", "m1")); r[0]["error"] == nil {
		t.Fatalf("an agent cannot discard a task with an open child: %v", r[0])
	}
	r := call(t, mk(""), discardLine(2, 11, "gone", "f1"))
	if r[0]["result"] == nil {
		t.Fatalf("the founder discards: %v", r[0])
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 12 AND parent_task = 10") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 10 AND blocks_on = 12") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 11") != 0 {
		t.Fatal("the child moves up with the wait, and the task's own waits are dropped")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 11 AND discarded_by = 'p1'") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM requests WHERE requester = 'sys' AND target = 'worker' AND body = 'T11 discarded by the founder: gone'") != 1 { // local-ref-ok
		t.Fatal("recorded as the founder's, and the owner is told")
	}
}

func TestADiscardedChildUnblocksItsParentsOwnerWithoutAResultNotice(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(20, 'parent', 'worker', 'manager', 1), (21, 'kid', 'other', 'other', 1)",
		"UPDATE tasks SET parent_task = 20 WHERE id = 21",
		"UPDATE tasks SET queued_by = 'manager' WHERE id = 20",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(20, 21, 1)")
	if r := call(t, mk("other"), discardLine(2, 21, "not needed", "o1")); r[0]["result"] == nil {
		t.Fatalf("%v", r[0])
	}
	if count(t, db, "SELECT COUNT(*) FROM requests WHERE target = 'worker' AND body = 'T21 discarded by other: not needed'") != 0 || // local-ref-ok
		count(t, db, "SELECT COUNT(*) FROM requests WHERE target = 'worker' AND body LIKE 'task T20 is unblocked - T21%'") != 1 || // local-ref-ok
		count(t, db, "SELECT COUNT(*) FROM task_requests WHERE task_id = 20") != 1 {
		t.Fatal("the parent's owner hears that the task is unblocked, and the child's discard is not told on its own")
	}
}

func TestAnOpenRequestRefusesTheDiscardAndWithdrawGoesThrough(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(30, 'a', 'worker', 'crew/asker', 1), (31, 'b', 'worker', 'crew/asker', 1)",
		"INSERT INTO requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(40, 'crew/asker', 'worker', 'do a', 'queued', 'task', 40, 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(30, 40)")
	r := call(t, mk("crew/asker"), discardLine(2, 30, "x", "m1"))
	if r[0]["error"] == nil || count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 30 AND discarded_by IS NULL") != 1 {
		t.Fatalf("a request still out refuses: %v", r[0])
	}
	w := call(t, mk("crew/asker"), `{"jsonrpc":"2.0","id":2,"method":"task.withdraw","params":{"task":31,"request_id":"w1"}}`)
	if w[0]["result"] == nil || count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 31 AND discard_reason = 'withdrawn by whoever opened it'") != 1 {
		t.Fatalf("the opener withdraws: %v", w[0])
	}
}

func TestClosingQueuedDeliveriesQuietly(t *testing.T) {
	t.Parallel()
	db, _ := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(50, 'a', 'worker', 'manager', 1, 1)",
		"INSERT INTO requests(id, requester, target, body, state, kind, queue_order, ts, landed_at, chain_id) VALUES(60, 'manager', 'worker', 'seen', 'queued', 'task', 60, 1, 5, '60'), (61, 'manager', 'worker', 'unseen', 'queued', 'task', 61, 1, NULL, '61')",
		"INSERT INTO task_requests(task_id, request_id) VALUES(50, 60), (50, 61)")
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	reqs, _ := taskRequests(tx, 50)
	for _, r := range reqs {
		if _, err := closeQueuedQuietly(tx, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if count(t, db, "SELECT COUNT(*) FROM requests WHERE id = 60 AND state = 'landed' AND queue_order IS NULL") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM requests WHERE id = 61 AND state = 'withdrawn' AND queue_order IS NULL") != 1 {
		t.Fatal("a landed one closes as read, an unseen one is withdrawn")
	}
	if count(t, db, "SELECT COUNT(*) FROM requests WHERE requester = 'worker' AND target = 'manager'") != 0 {
		t.Fatal("closing quietly writes no answer back")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 50 AND sent_at IS NULL") != 1 {
		t.Fatal("the task no longer reads as sent")
	}
}

// A request that already landed is in its holder's hands, and no cancel takes it back: the task's asker or the founder discards the task
// all the same, the request closes with it and the holder is told why. Anyone else is refused, and a request still waiting to be typed
// keeps refusing as before.
func TestTheAskerOrTheFounderDiscardsATaskWhoseRequestLandedAndTheHolderIsTold(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES(7, 'a', 'worker', 'crew/asker', 1, 1), (8, 'b', 'worker', 'crew/asker', 1, 1), "+
			"(9, 'c', 'worker', 'crew/asker', 1, NULL)",
		"INSERT INTO requests(id, requester, target, body, state, kind, queue_order, ts, landed_at, delivered_at) VALUES"+
			"(17, 'crew/asker', 'worker', 'do a', 'queued', 'task', 17, 1, 5, 5), (18, 'crew/asker', 'worker', 'do b', 'queued', 'task', 18, 1, 5, 5), "+
			"(19, 'crew/asker', 'worker', 'do c', 'queued', 'task', 19, 1, NULL, NULL)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(7, 17), (8, 18), (9, 19)")
	r := call(t, mk("other"), discardLine(2, 7, "x", "o1"))
	if msg := errText(r[0]); msg != "task T7 is in its holder's hands ("+dbpkg.MsgName(db, 17)+" (with worker)) - only crew/asker, who it answers to, or the founder can discard it now" ||
		count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 7 AND discarded_by IS NULL") != 1 {
		t.Fatalf("neither its asker nor the founder: %v", r[0])
	}
	f := &fakeTeller{}
	if r := call(t, mk("crew/asker", f), discardLine(2, 7, "not needed", "m1")); r[0]["error"] != nil {
		t.Fatalf("the asker discards: %v", r[0])
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 7 AND discarded_by = 'crew/asker'") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM requests WHERE id = 17 AND state != 'queued' AND queue_order IS NULL") != 1 {
		t.Fatal("the task is discarded and its landed request closed")
	}
	toldWorker := false
	for _, n := range f.told {
		toldWorker = toldWorker || n.To == "worker" && n.Text == "T7 discarded by crew/asker: not needed"
	}
	if !toldWorker {
		t.Fatalf("the holder is told in one line: %+v", f.told)
	}
	f = &fakeTeller{}
	if r := call(t, mk("", f), discardLine(2, 8, "folded into T7", "h1")); r[0]["error"] != nil ||
		count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 8 AND discarded_by = 'p1'") != 1 {
		t.Fatalf("the founder discards: %v", r[0])
	}
	toldWorker = false
	for _, n := range f.told {
		toldWorker = toldWorker || n.To == "worker" && strings.HasPrefix(n.Text, "T8 discarded by")
	}
	if !toldWorker {
		t.Fatalf("the holder is told of the founder's discard too: %+v", f.told)
	}
	if r := call(t, mk("crew/asker"), discardLine(2, 9, "x", "m2")); r[0]["error"] == nil {
		t.Fatalf("a request still waiting to be typed refuses as before: %v", r[0])
	}
}

// A chain of drafts is thrown away from the top: each one's closed blocker leaves the next a draft, told to nobody and given to nobody,
// and a task whose blockers have all closed can be discarded.
func TestAChainOfDraftsIsDiscardedFromTheTopWithNoDelivery(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	f := &fakeTeller{}
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(30, 'a', 'worker', 'manager', 1), (31, 'b', 'other', 'manager', 1), (32, 'c', 'other', 'manager', 1)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(31, 30, 1), (32, 31, 1)")
	for _, tid := range []int{30, 31, 32} {
		if r := call(t, mk("manager", f), discardLine(2, tid, "not needed", fmt.Sprintf("m%d", tid))); r[0]["result"] == nil {
			t.Fatalf("T%d: %v", tid, r[0])
		}
		if next := tid + 1; next <= 32 && taskState(t, db, int64(next)) != "draft" {
			t.Fatalf("T%d is %s once its blocker was discarded", next, taskState(t, db, int64(next)))
		}
	}
	if n := count(t, db, "SELECT COUNT(*) FROM requests WHERE target = 'other' AND (kind = 'task' OR body LIKE 'task T% is unblocked%')"); n != 0 || len(f.freed) != 0 { // local-ref-ok
		t.Fatalf("a draft was told it is unblocked or given out: %d requests, freed %v", n, f.freed)
	}
}
