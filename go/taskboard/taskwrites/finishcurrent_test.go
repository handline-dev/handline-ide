package taskwrites

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRunnerFinishTakesItsUnannouncedCurrentTask(t *testing.T) {
	for _, tc := range []struct{ name, method, target string }{
		{"done", "task.done", ""},
		{"handoff to agent", "task.handoff", "lander"},
		{"handoff to person", "task.handoff", "p1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newScreenEnv(t)
			e.task(1)
			sha := e.git("rev-parse", "HEAD")
			execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
			execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
			execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
			execArgs(t, e.d, "INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(123, 'gp', ?, 'work', 'queued', 'task', 123, 1)", e.worker)
			execArgs(t, e.d, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 123)")
			server := writesServer(e.worker, e.d, e.home, e.tell)
			work := rpc.ForwardWork{Node: "runner", SHA: sha}
			if tc.target == "p1" {
				work.Branch = "t1" // a person's turn must not publish a branch checked out in the workspace
			}
			ctx := rpc.WithForwardWork(context.Background(), work)
			target := tc.target
			if target == "lander" {
				target = e.lander
			}
			params := map[string]any{"task": json.Number("1"), "request_id": "first", "evidence": "finished", "to": target, "note": "finished"}
			_, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", tc.method, params)
			if err == nil || !strings.Contains(err.Error(), "try again in a minute") {
				t.Fatalf("first finish: %v", err)
			}
			if inHand, err := db.InHand(e.d, e.worker, 1); err != nil || !inHand {
				t.Fatalf("holder did not take the task: %v %v", inHand, err)
			}
			claim, ref, _, _, err := workrefs.Current(e.d, 1)
			if err != nil {
				t.Fatal(err)
			}
			e.git("update-ref", ref, sha)
			if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
				t.Fatal(err)
			}
			params["request_id"] = "second"
			if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", tc.method, params); err != nil {
				t.Fatalf("finish after copy: %v", err)
			}
			if count(t, e.d, "SELECT COUNT(*) FROM requests WHERE id = 123 AND state = 'queued'") != 0 {
				t.Fatal("finished task still has a queued delivery")
			}
		})
	}
}

func TestRunnerCannotFinishAnUnstartedMovedClaimWithACopy(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	sha := e.git("rev-parse", "HEAD")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner', claim = 1 WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	claim, ref, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.git("update-ref", ref, sha)
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", SHA: sha})
	_, err = server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{"task": json.Number("1"), "request_id": "moved", "evidence": "finished"})
	if err == nil || !strings.Contains(err.Error(), "moved and has not started") {
		t.Fatalf("unstarted move: %v", err)
	}
	if inHand, err := db.InHand(e.d, e.worker, 1); err != nil || inHand {
		t.Fatalf("unstarted move was taken: %v %v", inHand, err)
	}
}

func TestFinishDoesNotStartAnUntakenMoveOrAnotherHoldersTask(t *testing.T) {
	for _, tc := range []struct {
		name  string
		claim int
		agent string
	}{
		{"moved", 1, "holder"},
		{"another holder", 0, "other"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, _ := discardEnv(t)
			execArgs(t, database, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device, claim) VALUES(1, 'work', 'holder', 'manager', 1, 'runner', ?)", tc.claim)
			execArgs(t, database, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1)", tc.agent)
			started, err := startCurrentForFinish(database, tc.agent, 1, "runner")
			if err != nil || started || count(t, database, "SELECT COUNT(*) FROM events WHERE kind = 'task_start'") != 0 {
				t.Fatalf("started = %v, err = %v", started, err)
			}
		})
	}
}
