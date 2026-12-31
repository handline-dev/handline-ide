package taskwrites

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRunnerFinishRequiresCurrentTaskForChange(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "old work")
	e.commit(1)
	e.recordHead(1)
	old := e.git("rev-parse", "HEAD")
	e.edit("go/a.go", 1, 2, "new work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "t1")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'other', ?, 'gp', 1)", e.worker)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2) ON CONFLICT(agent) DO UPDATE SET current_task = 2", e.worker)
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "new-work", SHA: sha})
	params := map[string]any{"task": json.Number("1"), "to": e.lander, "note": "built", "request_id": "not-current"}
	_, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.handoff", params)
	if err == nil || !strings.Contains(err.Error(), "hl task start T1`, then try again in a minute") {
		t.Fatalf("finish of another task: %v", err)
	}
	recorded, err := db.TaskChangeOf(e.d, 1)
	if err != nil || recorded == nil || recorded.Tip != old {
		t.Fatalf("record changed: %+v %v", recorded, err)
	}
	if count(t, e.d, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND owner = ?", e.worker) != 1 {
		t.Fatal("holder changed")
	}
	_, err = server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{
		"task": json.Number("1"), "evidence": "finished", "branch": "new-work", "request_id": "done-not-current",
	})
	if err == nil || !strings.Contains(err.Error(), "hl task start T1`, then try again in a minute") {
		t.Fatalf("done naming a change: %v", err)
	}
	execArgs(t, e.d, "UPDATE agent_state SET current_task = 1 WHERE agent = ?", e.worker)
	execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', '{\"task_id\":1}')", e.worker)
	claim, ref, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.git("update-ref", ref, sha)
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	params["request_id"] = "current"
	if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.handoff", params); err != nil {
		t.Fatalf("finish of current task: %v", err)
	}
	recorded, err = db.TaskChangeOf(e.d, 1)
	if err != nil || recorded == nil || recorded.Tip != sha {
		t.Fatalf("new tip not recorded: %+v %v", recorded, err)
	}
}

func TestRunnerFinishOnOtherWorkspaceDevice(t *testing.T) {
	for _, tc := range []struct {
		name, node, method, target, branch string
		current, refuse, records           bool
	}{
		{"workspace device", "workspace", "task.handoff", "lander", "", false, false, true},
		{"workspace device named branch", "workspace", "task.handoff", "lander", "t1", false, false, true},
		{"third device landing", "runner", "task.handoff", "lander", "", true, true, false},
		{"third device landing named branch", "runner", "task.handoff", "lander", "t1", true, true, false},
		{"third device named branch", "runner", "task.done", "", "t1", true, true, false},
		{"third device answers", "runner", "task.done", "answers", "", true, true, false},
		{"third device ordinary handoff", "runner", "task.handoff", "checker", "", true, false, false},
		{"third device words done", "runner", "task.done", "", "", true, false, false},
		{"third device commit done", "runner", "task.done", "commit", "", true, false, false},
		{"third device sha done", "runner", "task.done", "sha", "", true, false, false},
		{"other task ordinary handoff", "runner", "task.handoff", "checker", "", false, false, false},
		{"other task on main workspace", "runner", "task.handoff", "checker", "", false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newScreenEnv(t)
			e.task(1)
			e.edit("go/a.go", 0, 1, "old")
			e.commit(1)
			e.recordHead(1)
			old := e.git("rev-parse", "HEAD")
			e.edit("go/a.go", 1, 2, "new")
			e.commit(1)
			newTip := e.git("rev-parse", "HEAD")
			worktree := ""
			if tc.node == "workspace" {
				e.git("checkout", "-q", "main")
				worktree = filepath.Join(t.TempDir(), "worktree")
				e.git("worktree", "add", "-q", worktree, "t1")
			}
			e.git("checkout", "-q", "-b", "stranger", "main")
			e.edit("go/a.go", 2, 3, "stranger")
			e.commit(2)
			execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1), ('workspace', 1)")
			workspace, err := team.WorkspaceOfAgent(e.d, e.worker)
			if err != nil {
				t.Fatal(err)
			}
			if tc.name != "other task on main workspace" {
				execArgs(t, e.d, "UPDATE workspaces SET machine = 'workspace' WHERE id = ?", workspace)
			}
			execArgs(t, e.d, "UPDATE tasks SET device = ? WHERE id = 1", tc.node)
			execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'other', ?, 'gp', 1)", e.worker)
			current := 2
			if tc.current {
				current = 1
			}
			execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, ?) ON CONFLICT(agent) DO UPDATE SET current_task = excluded.current_task", e.worker, current)
			if worktree != "" {
				execArgs(t, e.d, "UPDATE agent_state SET worktree = ? WHERE agent = ?", worktree, e.worker)
			}
			unplace := gitrun.Place(func(string) (gitrun.Machine, error) { return gitrun.Local{}, nil })
			defer unplace()
			target := e.checker
			if tc.target == "lander" {
				target = e.lander
			}
			params := map[string]any{"task": json.Number("1"), "to": target, "note": "finished", "evidence": "finished", "request_id": tc.name}
			if tc.branch != "" {
				params["branch"] = tc.branch
			}
			if tc.target == "answers" {
				params["answers"] = []any{map[string]any{"n": json.Number("1"), "test": "TestExample"}}
			}
			if tc.target == "commit" {
				params["commit"] = newTip
			}
			if tc.target == "sha" {
				params["evidence"] = e.git("rev-parse", "main")
			}
			server := writesServer(e.worker, e.d, e.home, e.tell)
			ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: tc.node, Branch: "t1", SHA: newTip})
			_, err = server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", tc.method, params)
			if tc.refuse && (err == nil || !strings.Contains(err.Error(), "workspace is on workspace and your session is on runner")) {
				t.Fatalf("expected refusal: %v", err)
			}
			if !tc.refuse && err != nil {
				t.Fatalf("finish: %v", err)
			}
			recorded, err := db.TaskChangeOf(e.d, 1)
			want := old
			if tc.records {
				want = newTip
			}
			if err != nil || recorded == nil || recorded.Tip != want {
				t.Fatalf("recorded %+v, want %s: %v", recorded, want, err)
			}
			if !tc.records && count(t, e.d, "SELECT COUNT(*) FROM task_branches WHERE task_id = 1") != 0 {
				t.Fatal("recorded a stranger branch")
			}
		})
	}
}

func TestRunnerCanFinishAnotherTaskWithoutAChange(t *testing.T) {
	for _, method := range []string{"task.handoff", "task.done"} {
		t.Run(method, func(t *testing.T) {
			e := newScreenEnv(t)
			e.task(1)
			execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'other', ?, 'gp', 1)", e.worker)
			execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2) ON CONFLICT(agent) DO UPDATE SET current_task = 2", e.worker)
			server := writesServer(e.worker, e.d, e.home, e.tell)
			ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner"})
			params := map[string]any{"task": json.Number("1"), "to": e.checker, "note": "finished", "evidence": "finished", "request_id": method}
			if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", method, params); err != nil {
				t.Fatalf("finish without change: %v", err)
			}
		})
	}
}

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
			short, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			ctx := rpc.WithForwardWork(short, work)
			target := tc.target
			if target == "lander" {
				target = e.lander
			}
			params := map[string]any{"task": json.Number("1"), "request_id": "first", "evidence": "finished", "to": target, "note": "finished"}
			_, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", tc.method, params)
			if err == nil || !errors.Is(err, context.DeadlineExceeded) {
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
			ctx = rpc.WithForwardWork(context.Background(), work)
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
