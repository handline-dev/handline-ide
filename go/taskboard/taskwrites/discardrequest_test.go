package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/taskboard/ownercomments"
)

type requestDiscardTeller struct {
	fakeTeller
	stops []int64
}

func (teller *requestDiscardTeller) Cancelled(task int64, by, owner string, stop bool, closed []Retired) {
	if stop {
		teller.stops = append(teller.stops, task)
	}
	teller.fakeTeller.Cancelled(task, by, owner, stop, closed)
}

func TestDiscardRequestConfirmsAndEndsAllOpenWork(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task, queued_by, done_evidence, done_at) VALUES "+
			"(1, 'request', 'manager', 'p1', 1, 1, NULL, 'p1', NULL, NULL), "+
			"(2, 'child', 'worker', 'manager', 1, 1, 1, 'manager', NULL, NULL), "+
			"(3, 'grandchild', 'other', 'worker', 1, 1, 2, 'worker', NULL, NULL), "+
			"(4, 'beside', 'worker', 'manager', 1, 1, NULL, 'manager', NULL, NULL), "+
			"(5, 'draft', 'worker', 'manager', 1, 1, 1, NULL, NULL, NULL), "+
			"(6, 'finished', 'worker', 'manager', 1, 1, 1, 'manager', 'done', 2), "+
			"(7, 'other request', 'other', 'manager', 1, 7, NULL, 'manager', NULL, NULL)",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1), (7, 4, 1)")
	line := func(key, extra string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":1,"reason":"gone","request_id":%q%s}}`, key, extra)
	}
	for _, who := range []string{"", "manager"} {
		r := call(t, mk(who), line("refuse-"+who, `,"confirm_request_work":false`))[0]
		if r["error"] == nil || !strings.Contains(fmt.Sprint(r["error"]), "T4") {
			t.Fatalf("%q must see the work beside the request: %v", who, r)
		}
	}
	if r := call(t, mk("manager"), line("agent-confirm", `,"confirm_request_work":true`))[0]; r["error"] == nil {
		t.Fatalf("an agent cannot confirm: %v", r)
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id <= 5 AND discarded_by IS NOT NULL") != 0 {
		t.Fatal("refusal must leave every task open")
	}
	r := call(t, mk("", &fakeTeller{}), line("confirm", `,"confirm_request_work":true`))[0]
	if r["error"] != nil {
		t.Fatalf("confirmed discard: %v", r)
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id <= 5 AND discarded_by = 'p1'") != 5 ||
		count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 6 AND done_evidence = 'done' AND discarded_by IS NULL") != 1 {
		t.Fatal("all open work must end; finished work stays finished")
	}
	if count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'discard_batch'") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_held' AND json_extract(payload, '$.task_id') IN (1,2,3,4,5)") != 0 ||
		count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 7 AND blocks_on = 4") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_held' AND json_extract(payload, '$.task_id') = 7") != 1 {
		t.Fatal("one batch, no internal holds, external dependent remains blocked")
	}
}

func TestDiscardRequestWithExternalBlockerDropsItsOwnWait(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by) VALUES "+
		"(1, 'request', 'manager', 'p1', 1, 1, 'p1'), (2, 'work', 'worker', 'manager', 1, 1, 'manager'), "+
		"(3, 'other request', 'other', 'manager', 1, 3, 'manager')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1)")
	r := call(t, mk("", &fakeTeller{}), `{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":1,"confirm_request_work":true,"request_id":"confirm"}}`)[0]
	if r["error"] != nil {
		t.Fatal(r)
	}
	if count(t, db, "SELECT COUNT(*) FROM task_blocks WHERE task_id = 2 AND blocks_on = 3") != 0 ||
		count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 3 AND discarded_by IS NULL") != 1 ||
		count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'task_held' AND json_extract(payload, '$.task_id') = 3") != 0 {
		t.Fatal("discarded work drops its wait without holding the other request")
	}
}

func TestDiscardRequestBatchIsAtomicAndUsesRequestReason(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, parent_task) VALUES "+
		"(1, 'request', 'manager', 'p1', 1, 1, NULL), (2, 'work', 'worker', 'manager', 1, 1, 1), "+
		"(3, 'other', 'worker', 'manager', 1, NULL, NULL)")
	line := func(key, extra string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"tasks":[2,3,1],"reasons":{"3":"other","1":"request reason"},"request_id":%q%s}}`, key, extra)
	}
	if r := call(t, mk(""), line("no-confirm", ""))[0]; r["error"] == nil {
		t.Fatal("batch requires confirmation")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE discarded_by IS NOT NULL") != 0 {
		t.Fatal("refused batch must discard nothing")
	}
	if r := call(t, mk(""), line("confirm-batch", `,"confirm_request_work":true`))[0]; r["error"] != nil {
		t.Fatal(r)
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id IN (1,2) AND discard_reason = 'request reason'") != 2 ||
		count(t, db, "SELECT COUNT(*) FROM events WHERE kind = 'discard_batch'") != 1 {
		t.Fatal("the work inherits its request's reason and the batch is recorded once")
	}
}

func TestDiscardRequestAndNewChildSerialize(t *testing.T) {
	db, mk := discardEnv(t)
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES "+
		"(1, 'request', 'manager', 'p1', 1, 1, 'open', 'p1')")
	discarder, creator := mk("", &fakeTeller{}), mk("manager", &fakeTeller{})
	start := make(chan struct{})
	discarded := make(chan map[string]any, 1)
	created := make(chan map[string]any, 1)
	go func() {
		<-start
		discarded <- call(t, discarder, `{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"task":1,"confirm_request_work":true,"request_id":"discard"}}`)[0]
	}()
	go func() {
		<-start
		created <- call(t, creator, `{"jsonrpc":"2.0","id":1,"method":"task.new","params":{"owner":"worker","title":"new work","body":"b","parent":1,"request_id":"new"}}`)[0]
	}()
	close(start)
	discardResult, createResult := <-discarded, <-created
	if discardResult["error"] != nil {
		t.Fatalf("discard failed: %v", discardResult)
	}
	if createResult["error"] != nil && !strings.Contains(fmt.Sprint(createResult["error"]), "discarded") {
		t.Fatalf("new task failed for an unexpected reason: %v", createResult)
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND discarded_by IS NOT NULL") != 1 {
		t.Fatal("discard did not commit")
	}
	if count(t, db, "SELECT COUNT(*) FROM tasks WHERE request = 1 AND done_evidence IS NULL AND discarded_by IS NULL") != 0 {
		t.Fatal("new work survived the request discard")
	}
}

func TestDiscardRequestStopsTurnHolderOnce(t *testing.T) {
	database, home, mk := discardEnvHome(t)
	exec(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, queued_by) VALUES "+
		"(1, 'request', 'manager', 'p1', 1, 1, 'p1'), (2, 'work', 'other', 'manager', 1, 1, 'manager')",
		"INSERT INTO board_requests(id, ts, requester, target, body, kind, state, edge_ok) VALUES(10, 1, 'manager', 'worker', 'work', 'task', 'queued', 1)",
		"INSERT INTO task_requests(task_id, request_id) VALUES(2, 10)",
		"INSERT INTO agent_state(agent, state, current_task, updated) VALUES('worker', 'RUNNING', 2, 1)")
	if err := db.PushTurn(database, 2, db.Turn{Agent: teamtest.Key(t, home, "worker"), By: teamtest.Key(t, home, "manager"), Since: 1}); err != nil {
		t.Fatal(err)
	}
	teller := &requestDiscardTeller{}
	r := call(t, mk("", teller), `{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"task":1,"confirm_request_work":true,"request_id":"discard"}}`)[0]
	if r["error"] != nil {
		t.Fatal(r)
	}
	if fmt.Sprint(teller.stops) != "[2]" {
		t.Fatalf("turn holder must get one stop: %v", teller.stops)
	}
}

func TestRefusedDiscardBatchKeepsOwnerCommentEvidence(t *testing.T) {
	database, home, mk := discardEnvHome(t)
	exec(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'worker', 'manager', 1)")
	if err := ownercomments.Keep(home, 1, 9, "p1"); err != nil {
		t.Fatal(err)
	}
	r := call(t, mk(""), `{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"tasks":[1,999],"request_id":"discard"}}`)[0]
	if r["error"] == nil {
		t.Fatal("missing second task must refuse the batch")
	}
	if _, ok := ownercomments.Author(home, 1, 9); !ok {
		t.Fatal("a rolled-back discard must keep comment evidence")
	}
}
