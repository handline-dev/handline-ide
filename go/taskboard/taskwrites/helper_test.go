package taskwrites

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

type selfHandoffTeller struct{ fakeTeller }

type busyHelperTeller struct{ fakeTeller }

func (*busyHelperTeller) AtWork(string) bool { return true }

func TestHelperHandbackIsRefusedOnce(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper")
	worker := teamtest.Key(t, home, "crew/worker")
	helper := teamtest.Key(t, home, "crew/helper")
	execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
	execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, ?, 1)", helper, worker)
	teller := &busyHelperTeller{}
	server := writesServer(helper, database, home, teller)
	request := func(id string) map[string]any {
		return call(t, server, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.handoff","params":{"task":1,"to":%q,"note":"cannot continue","request_id":%q}}`, worker, id))[0]
	}
	if result := request("first"); result["error"] == nil {
		t.Fatalf("first handback was accepted: %v", result)
	}
	if result := request("second"); result["result"] == nil {
		t.Fatalf("second handback was refused: %v", result)
	}
}

func TestHelperHandbackWithCommitDoesNotSpendReminder(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper")
	worker := teamtest.Key(t, home, "crew/worker")
	helper := teamtest.Key(t, home, "crew/helper")
	execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
	execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, ?, 1)", helper, worker)
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	teller := &busyHelperTeller{}
	const hasCommit = true
	if why, err := helperHandbackRefusal(tx, teller, 1, helper, worker, hasCommit); err != nil || why != "" {
		t.Fatalf("handback with a commit: %q, %v", why, err)
	}
	if why, err := helperHandbackRefusal(tx, teller, 1, helper, worker, !hasCommit); err != nil || why == "" {
		t.Fatalf("handback without a commit: %q, %v", why, err)
	}
}

func TestHelperHandbackWithOwnBranchCommitPasses(t *testing.T) {
	e := newScreenEnv(t)
	e.worktree()
	e.plainTask(1, "helper-change", "main")
	e.edit("go/a.go", 0, 1, "change")
	e.git("commit", "-q", "-m", "change")
	execArgs(t, e.d, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", e.checker, e.worker)
	server := writesServer(e.worker, e.d, e.home, &busyHelperTeller{})
	result := call(t, server, fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.handoff","params":{"task":1,"to":%q,"note":"done","request_id":"with-commit"}}`, e.checker))[0]
	if result["result"] == nil {
		t.Fatalf("handback with a commit was refused: %v", result)
	}
}

func TestHireChecksForDeliveryInItsTransaction(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper")
	worker := teamtest.Key(t, home, "crew/worker")
	helper := teamtest.Key(t, home, "crew/helper")
	execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
	execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, ?, 1)", worker, worker)
	execArgs(t, database, "INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts, delivered_at) VALUES(10, ?, ?, 'work', 'queued', 'task', 10, 1, 1)", worker, worker)
	exec(t, database, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)")
	tx, err := database.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := checkHelperHire(tx, 1, helper); err == nil {
		t.Fatal("hire accepted after delivery")
	}
	if _, err := tx.Exec("UPDATE board_requests SET state = 'done' WHERE id = 10"); err != nil {
		t.Fatal(err)
	}
	if err := checkHelperHire(tx, 1, helper); err == nil {
		t.Fatal("hire accepted after a delivered request settled")
	}
	if _, err := tx.Exec("UPDATE tasks SET owner = ? WHERE id = 1", helper); err != nil {
		t.Fatal(err)
	}
	if err := checkHelperHire(tx, 1, helper); err == nil {
		t.Fatal("hire accepted after the holder changed")
	}
	if _, err := tx.Exec("UPDATE tasks SET owner = ? WHERE id = 1", worker); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("UPDATE board_requests SET requester = ?, state = 'queued', delivered_at = NULL WHERE id = 10", helper); err != nil {
		t.Fatal(err)
	}
	if err := checkHelperHire(tx, 1, helper); err == nil {
		t.Fatal("hire accepted after a helper handed the task back")
	}
	if _, err := tx.Exec("UPDATE agents SET hired_for = NULL WHERE 'a' || id = ?", helper); err != nil {
		t.Fatal(err)
	}
	if err := checkHelperHire(tx, 1, helper); err == nil {
		t.Fatal("hire accepted after the helper was released")
	}
}

func (teller *selfHandoffTeller) TaskAsk(tx *sql.Tx, in AskReq) (*Asked, error) {
	if in.From == in.To && !in.System {
		return &Asked{Msg: "an agent cannot ask itself"}, nil
	}
	return teller.fakeTeller.TaskAsk(tx, in)
}

func TestRemoteTakeBackKeepsTheHelpersWork(t *testing.T) {
	home := t.TempDir()
	database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper")
	worker := teamtest.Key(t, home, "crew/worker")
	helper := teamtest.Key(t, home, "crew/helper")
	execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
	execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, ?, 1), (2, 'other', ?, ?, 1)", helper, worker, worker, worker)
	execArgs(t, database, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2)", worker)
	exec(t, database, "INSERT INTO task_refs(task, claim, ref, sha, folder) VALUES(1, 0, 'refs/handline/work/1-0', 'old-sha', 'old-folder')")
	change := db.RecordedChange{Task: 1, Repo: "old-folder", Branch: "helper-work", Base: "base", Tip: "old-sha"}
	if err := db.RecordTaskChange(database, change, 1); err != nil {
		t.Fatal(err)
	}
	teller := &selfHandoffTeller{}
	server := writesServer(worker, database, home, teller)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "unrelated", SHA: "other-sha"})
	result, err := server.DispatchContext(ctx, server.AgentCaller(worker), "hl", "", "task.handoff", map[string]any{"task": json.Number("1"), "to": worker, "note": "taking it back", "request_id": "take"})
	if err != nil {
		t.Fatal(err)
	}
	if result == nil || count(t, database, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = ?", worker) != 1 ||
		count(t, database, "SELECT COUNT(*) FROM task_requests tr JOIN requests r ON r.id = tr.request_id WHERE tr.task_id = 1 AND r.target = ? AND r.state = 'queued'", worker) != 1 {
		t.Fatalf("remote take-back did not move the task and link a delivery: %v", result)
	}
	got, err := db.TaskChangeOf(database, 1)
	if err != nil || got == nil || got.Repo != change.Repo || got.Tip != change.Tip || got.Branch != change.Branch {
		t.Fatalf("recorded change changed: %+v, %v", got, err)
	}
	if count(t, database, "SELECT COUNT(*) FROM task_refs WHERE task = 1 AND ref = 'refs/handline/work/1-0' AND sha = 'old-sha' AND folder = 'old-folder'") != 1 {
		t.Fatal("the helper's work ref changed")
	}
}

func TestStoppedHelpersAgentCanDiscardItsTask(t *testing.T) {
	for _, tc := range []struct {
		name, caller          string
		open, landed, allowed bool
	}{
		{"queued", "worker", false, false, true},
		{"landed", "worker", false, true, true},
		{"another agent", "other", false, false, false},
		{"session still open", "worker", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper", "crew/other")
			worker := teamtest.Key(t, home, "crew/worker")
			helper := teamtest.Key(t, home, "crew/helper")
			caller := worker
			if tc.caller == "other" {
				caller = teamtest.Key(t, home, "crew/other")
			}
			execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
			execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', ?, ?, 1)", helper, worker)
			execArgs(t, database, "INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'daemon', ?, 'brief', 'queued', 'task', 10, 1)", helper)
			exec(t, database, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)")
			if tc.landed {
				exec(t, database, "UPDATE board_requests SET state = 'landed', landed_at = 1, delivered_at = 1 WHERE id = 10")
			}
			if tc.open {
				execArgs(t, database, "INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?, 'RUNNING', 1, 'terminal')", helper)
			} else {
				execArgs(t, database, "INSERT INTO agent_state(agent, state, updated, closed_at) VALUES(?, 'IDLE', 1, 1)", helper)
			}
			result := call(t, writesServer(caller, database, home, &fakeTeller{}), fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"task.discard","params":{"task":1,"reason":"not needed","request_id":%q}}`, tc.name))[0]
			if (result["result"] != nil) != tc.allowed {
				t.Fatalf("discard: %v", result)
			}
			if tc.allowed && count(t, database, "SELECT COUNT(*) FROM requests WHERE id = 10 AND (state <> 'queued' OR queue_order IS NULL)") != 1 {
				t.Fatal("the helper's open request was not closed")
			}
			if tc.allowed && !tc.open && count(t, database, "SELECT COUNT(*) FROM requests WHERE target = ? AND kind = 'say' AND state = 'queued'", helper) != 0 {
				t.Fatal("discard woke the helper without a session")
			}
		})
	}
}

func TestHelpersAgentCanTakeItsTaskBack(t *testing.T) {
	for _, hiringAgent := range []bool{false, true} {
		t.Run(fmt.Sprintf("hiring agent %t", hiringAgent), func(t *testing.T) {
			home := t.TempDir()
			database := teamtest.Seed(t, home, "crew", "crew/worker", "crew/helper", "crew/other")
			worker := teamtest.Key(t, home, "crew/worker")
			helper := teamtest.Key(t, home, "crew/helper")
			caller := teamtest.Key(t, home, "crew/other")
			if hiringAgent {
				caller = worker
			}
			execArgs(t, database, "UPDATE agents SET hired_from = ?, hired_for = 1 WHERE 'a' || id = ?", worker, helper)
			execArgs(t, database, "INSERT INTO agent_state(agent, state, updated, closed_at) VALUES(?, 'IDLE', 1, 1)", helper)
			execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, queued_by, created_at) VALUES(1, 'work', ?, ?, ?, 1)", helper, worker, worker)
			execArgs(t, database, "INSERT INTO board_requests(id, requester, target, body, state, kind, ts) VALUES(11, ?, ?, 'original brief', 'landed', 'task', 1)", worker, helper)
			exec(t, database, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 11)")
			execArgs(t, database, "INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, 'daemon', ?, 'brief', 'queued', 'task', 10, 1)", helper)
			exec(t, database, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)")
			tx, err := database.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			teller := &selfHandoffTeller{}
			_, asked, err := handOff(tx, home, teller, 1, caller, caller, "taking it back", []string{worker, caller, helper}, notSystem)
			if err != nil {
				t.Fatal(err)
			}
			if asked.OK != hiringAgent {
				t.Fatalf("take back: %+v", asked)
			}
			if !hiringAgent {
				return
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if count(t, database, "SELECT COUNT(*) FROM requests WHERE id = 10 AND state <> 'queued'") != 1 ||
				count(t, database, "SELECT COUNT(*) FROM task_requests tr JOIN requests r ON r.id = tr.request_id WHERE tr.task_id = 1 AND r.target = ? AND r.body LIKE '%brief%'", worker) != 1 {
				t.Fatal("handoff did not retire the old request and link the brief")
			}
		})
	}
}
