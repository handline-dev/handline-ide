package reads

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestRequestProgressIncludesWorkAfterItsRootEnds(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'request', 'a1', 'p1', ?, 'p1', 1, 'done', ?)", now-30, now-10)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, delivered_at) VALUES(2, 'work', 'a2', 'a1', ?, 'a1', 1, ?)", now-20, now-5)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a2', 'RUNNING', ?, 2, '%1')", now-5)
	view := requestsViewOf(t, e, nil)
	rows := view["in_progress"].([]map[string]any)
	if len(rows) != 1 || rows[0]["task"] != int64(1) || rows[0]["state"] != "running" {
		t.Fatalf("in progress: %+v", rows)
	}
	if len(view["ended"].([]map[string]any)) != 0 {
		t.Fatalf("also ended: %+v", view["ended"])
	}
}

// A request's row counts the tasks right under it, the ones task.get lists: drafts too, a discarded one and a sub-task's own not.
func TestRequestProgressCountsItsSubtasks(t *testing.T) {
	e := testEnv(t)
	run(t, e, `INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, parent_task, done_evidence, done_at, discarded_by, discarded_at) VALUES
		(1, 'request', 'a1', 'p1', 1, 'p1', 1, NULL, NULL, NULL, NULL, NULL), (2, 'none under it', 'a1', 'p1', 1, 'p1', 2, NULL, NULL, NULL, NULL, NULL),
		(3, 'done', 'a2', 'a1', 1, 'a1', 1, 1, 'ok', 50, NULL, NULL), (4, 'queued', 'a2', 'a1', 1, 'a1', 1, 1, NULL, NULL, NULL, NULL),
		(5, 'draft', 'a2', 'a1', 1, NULL, 1, 1, NULL, NULL, NULL, NULL), (6, 'discarded', 'a2', 'a1', 1, 'a1', 1, 1, NULL, NULL, 'a1', 60),
		(7, 'under a sub-task', 'a2', 'a2', 1, 'a2', 1, 3, 'ok', 40, NULL, NULL)`)
	rows := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)
	if len(rows) != 2 || fmt.Sprint(rows[0]["subtasks"]) != "map[done:1 total:3]" || fmt.Sprint(rows[1]["subtasks"]) != "map[done:0 total:0]" {
		t.Fatalf("%+v", rows)
	}
	subs := taskDetail(t, e, 1)["subtasks"].([]any)
	if len(subs) != 4 || subs[0].(map[string]any)["done"] != ts(int64(50)) || subs[1].(map[string]any)["done"] != nil {
		t.Fatalf("%+v", subs)
	}
}

func TestAFinishedSubtaskSaysWhatItsCommitsChanged(t *testing.T) {
	e := testEnv(t)
	run(t, e, `INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, done_evidence, done_at) VALUES
		(1, 'request', 'a1', 'p1', 1, NULL, NULL, NULL), (2, 'two commits', 'a2', 'a1', 1, 1, 'ok', 50), (3, 'no note', 'a2', 'a1', 1, 1, 'ok', 60)`)
	change := db.RecordedChange{Task: 2, Repo: "/r", Commits: []gitrun.AuthoredCommit{
		{SHA: "b", Key: gitrun.AuthorKey{Date: 20}, Notes: []gitrun.ReleaseNote{{Kind: "fixed", Sentence: "It ends: once"}}},
		{SHA: "a", Key: gitrun.AuthorKey{Date: 10}, Notes: []gitrun.ReleaseNote{{Kind: "new", Sentence: "One"}, {Kind: "faster", Sentence: "Two"}}}}}
	if err := db.RecordTaskChange(e.DB, change, 1); err != nil {
		t.Fatal(err)
	}
	want := "[map[kind:new sentence:One] map[kind:faster sentence:Two] map[kind:fixed sentence:It ends: once]]"
	task := taskDetail(t, e, 1)
	subs := task["subtasks"].([]any)
	if got := fmt.Sprint(subs[0].(map[string]any)["release_notes"]); got != want {
		t.Fatalf("the sub-task's: %s", got)
	}
	if got := fmt.Sprint(taskDetail(t, e, 2)["release_notes"]); got != want {
		t.Fatalf("its own page's: %s", got)
	}
	if fmt.Sprint(subs[1].(map[string]any)["release_notes"], task["release_notes"]) != "[] []" {
		t.Fatalf("none: %+v", task)
	}
}

func TestRequestProgressStateAndStoppedWork(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, delivered_at) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1, 10), (2, 'other work', 'a2', 'a1', 1, 'a1', 1, 20)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, stop_since, terminal) VALUES('a1', 'RUNNING', 10, 1, NULL, '%1'), ('a2', 'STALLED', 80, 2, 30, NULL)")
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["state"] != "running" || row["since"] != ts(int64(10)) || len(row["running"].([]map[string]any)) != 1 || len(row["stopped"].([]map[string]any)) != 1 {
		t.Fatalf("running beside stopped: %+v", row)
	}
	run(t, e, "UPDATE tasks SET done_evidence='done', done_at=100 WHERE id=1")
	row = requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["state"] != "stopped" || row["since"] != ts(int64(30)) {
		t.Fatalf("stopped: %+v", row)
	}
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'choose', 'a2', 40)")
	row = requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["state"] != "your_turn" || row["since"] != ts(int64(40)) {
		t.Fatalf("your turn: %+v", row)
	}
}

func TestARequestWhoseWorkTheDaemonGaveUpOnReadsStopped(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1)")
	chase := db.Chase{Task: 1, Agent: "a1", Cause: "held_ask"}
	for range 4 {
		if _, _, err := db.CountTry(e.DB, chase, "why", 40); err != nil {
			t.Fatal(err)
		}
	}
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["state"] != "stopped" || row["since"] != ts(int64(40)) {
		t.Fatalf("%+v", row)
	}
}

func TestRequestProgressDoesNotCountAnotherRequestsBlockerAsRunning(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1), (2, 'other request', 'a2', 'p1', 1, 'p1', 2)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 5)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a2', 'RUNNING', 1, 2, '%1')")
	rows := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)
	if len(rows) != 2 || rows[0]["state"] != "up_next" || rows[0]["since"] != ts(int64(5)) || fmt.Sprint(rows[0]["next"]) != "map[agent:a2 behind:other_request task:1 title:request]" {
		t.Fatalf("blocker: %+v", rows)
	}
}

func TestRequestProgressNamesTheWorkAhead(t *testing.T) {
	for _, test := range []struct {
		name, want   string
		tasks, ahead sqltext.SQL
		since        int64
	}{
		{"own blocked root", "map[agent:<nil> behind:<nil> task:2 title:child]", "(1, 'request', 'a1', 'p1', 1, 'p1', 2, 1), (2, 'child', 'a2', 'a1', 1, 'a1', 3, 1)", "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 5)", 3},
		{"agent other work", "map[agent:a1 behind:other_work task:1 title:request]", "(1, 'request', 'a1', 'p1', 1, 'p1', 4, 1), (2, 'other work', 'a1', 'a2', 1, 'a2', 2, NULL)", "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'RUNNING', 2, 2)", 4},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := testEnv(t)
			run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, request) VALUES"+test.tasks)
			run(t, e, test.ahead)
			row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
			if row["state"] != "up_next" || row["since"] != ts(test.since) || fmt.Sprint(row["next"]) != test.want {
				t.Fatalf("work ahead: %+v", row)
			}
		})
	}
}

func TestRequestProgressUsesTheAgentHoldingTheTurn(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, delivered_at, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 10, 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'a2', 'work', 'a1', 20)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a2', 'RUNNING', 20, 1, '%1')")
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	work := row["running"].([]map[string]any)
	if row["state"] != "running" || len(work) != 1 || work[0]["agent"] != "a2" {
		t.Fatalf("turn: %+v", row)
	}
}

func TestRequestProgressDoesNotRunWhileAnotherPersonHasTheTurn(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, delivered_at, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 10, 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p2', 'choose', 'a1', 20)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'RUNNING', 10, 1)")
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["state"] == "running" {
		t.Fatalf("another person's turn: %+v", row)
	}
}

func TestRequestProgressAndEndedBelongOnlyToTheirRequester(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'mine', 'a1', 'p1', ?, 'p1', 1, NULL, NULL), (2, 'theirs', 'a2', 'p2', ?, 'p2', 2, NULL, NULL), (3, 'theirs ended', 'a2', 'p2', ?, 'p2', 3, 'done', ?)", now-30, now-30, now-30, now-10)
	view := requestsViewOf(t, e, nil)
	rows := view["in_progress"].([]map[string]any)
	if len(rows) != 1 || rows[0]["task"] != int64(1) || len(view["ended"].([]map[string]any)) != 0 {
		t.Fatalf("another person's work: %+v", view)
	}
}

func TestAnUnacceptedInviteDoesNotHideAnUnknownRequest(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO people(id, display_name, role, created_at, invite_expires_at, join_state) VALUES(2, 'Invite', 'member', 1, ?, 'invited')", now+3600)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'open', 'a1', 'a1', ?, 'a1', 1, NULL, NULL), (2, 'ended', 'a1', 'a1', ?, 'a1', 2, 'done', ?)", now-30, now-30, now-10)
	view := requestsViewOf(t, e, nil)
	if len(view["in_progress"].([]map[string]any)) != 1 || len(view["ended"].([]map[string]any)) != 1 {
		t.Fatalf("an invite made the sole person lose requests: %+v", view)
	}
}

func TestRequestProgressReportsEachStopTime(t *testing.T) {
	for _, test := range []struct {
		name, want string
		setup      func(*testing.T, *Env)
	}{
		{"usage", "usage_limit", func(t *testing.T, e *Env) {
			run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES('a1', '{"limit_wait":{"since":"1970-01-01T00:00:31Z"}}', 31)`)
		}},
		{"offline", "device_offline", func(_ *testing.T, e *Env) { e.AgentAwaySince = func(string) (string, int64) { return "machine", 31 } }},
		{"stopped", "stopped", func(t *testing.T, e *Env) {
			run(t, e, "UPDATE agent_state SET state='STALLED', stop_since=31, updated=99 WHERE agent='a1'")
		}},
		{"pause", "paused", func(t *testing.T, e *Env) {
			run(t, e, "INSERT INTO meta(name, value, updated) VALUES('daemon_pause', '{\"since\":31}', 31)")
			run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'a9', 'a1', 'work', 'queued', 'task', 1)")
			run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := testEnv(t)
			run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1)")
			run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 99, 1)")
			test.setup(t, e)
			row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
			stopped := row["stopped"].([]map[string]any)
			if row["state"] != "stopped" || row["since"] != ts(int64(31)) || len(stopped) != 1 || stopped[0]["reason"] != test.want {
				t.Fatalf("stop: %+v", row)
			}
		})
	}
}

func TestRequestProgressDoesNotTreatClosedAgentsAsRunning(t *testing.T) {
	for _, test := range []struct {
		name, state, reason string
		closed              int64
		limited             bool
	}{
		{"closed", "IDLE", "", 10, false},
		{"never started", "IDLE", "", 0, false},
		{"retry", "DEGRADED", "", 10, false},
		{"stalled", "STALLED", "stopped", 10, false},
		{"limited", "IDLE", "usage_limit", 10, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := testEnv(t)
			run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, delivered_at, request) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 5, 8, 1)")
			run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, closed_at, terminal, stop_kind, stop_since) VALUES('a1', ?, 99, 1, NULLIF(?, 0), CASE WHEN ?=0 THEN NULL ELSE '%1' END, 'retry', 31)", test.state, test.closed, test.closed)
			if test.limited {
				run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES('a1', '{"limit_wait":{"since":"1970-01-01T00:00:31Z"}}', 31)`)
			}
			row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
			if test.reason == "" {
				if row["state"] != "up_next" || len(row["stopped"].([]map[string]any)) != 0 || row["since"] != ts(int64(5)) {
					t.Fatalf("closed: %+v", row)
				}
			} else if row["state"] != "stopped" || row["since"] != ts(int64(31)) || row["stopped"].([]map[string]any)[0]["reason"] != test.reason {
				t.Fatalf("closed and stopped: %+v", row)
			}
		})
	}
}

func TestRequestProgressSinceFollowsTheEarliestStillRunningTask(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, delivered_at) VALUES(1, 'request', 'a1', 'p1', 1, 'p1', 1, 10), (2, 'second', 'a2', 'a1', 1, 'a1', 1, 20)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a1', 'RUNNING', 10, 1, '%1'), ('a2', 'RUNNING', 20, 2, '%2')")
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["since"] != ts(int64(10)) || row["running"].([]map[string]any)[0]["task"] != int64(1) {
		t.Fatalf("both: %+v", row)
	}
	run(t, e, "UPDATE tasks SET done_evidence='done', done_at=30 WHERE id=1")
	row = requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["since"] != ts(int64(20)) || len(row["running"].([]map[string]any)) != 1 {
		t.Fatalf("second: %+v", row)
	}
}

func TestRequestProgressKeepsItsStateWhilePutOff(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, delivered_at) VALUES(1, 'request', 'a1', 'p1', ?, 'p1', 1, ?)", now-20, now-10)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task, terminal) VALUES('a1', 'RUNNING', ?, 1, '%1')", now-10)
	deferNav(t, e, `{"task:1":{"until":"`+stamp(now+3600)+`"}}`)
	row := requestsViewOf(t, e, nil)["in_progress"].([]map[string]any)[0]
	if row["later"] != true || row["state"] != "running" || row["since"] != ts(now-10) {
		t.Fatalf("put off: %+v", row)
	}
}

func TestRequestDecisionDoesNotHideItsUnseenResult(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'request', 'a1', 'p1', ?, 'p1', 1, 'part done', ?)", now-100, now-30)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request) VALUES(2, 'work', 'a2', 'a1', ?, 'a1', 1)", now-40)
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p1', 'yes', ?)", now-60)
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'p1', 'task_turn_pop', '{"task_id":1,"agent":"p1","to":"a1","comment":1}')`, now-60)
	view := requestsViewOf(t, e, nil)
	decisions := view["decided"].([]map[string]any)
	if len(view["in_progress"].([]map[string]any)) != 1 || len(decisions) != 1 || decisions[0]["new"] != false {
		t.Fatalf("work open: %+v", view)
	}
	run(t, e, "UPDATE tasks SET done_evidence='finished', done_at=? WHERE id=2", now-10)
	view = requestsViewOf(t, e, nil)
	if len(view["ended"].([]map[string]any)) != 1 || len(view["decided"].([]map[string]any)) != 0 || view["counts"].(map[string]any)["new"] != 1 {
		t.Fatalf("unseen result: %+v", view)
	}
	if err := db.SetCursor(e.DB, db.ResultSeenKey("p1", 2), now); err != nil {
		t.Fatal(err)
	}
	view = requestsViewOf(t, e, nil)
	decisions = view["decided"].([]map[string]any)
	if len(view["ended"].([]map[string]any)) != 0 || len(decisions) != 1 || decisions[0]["kind"] != "task" || decisions[0]["new"] != false {
		t.Fatalf("seen result: %+v", view)
	}
}

func TestUnseenEndedRequestDoesNotShortenTheDecisionsPage(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	for id := 1; id <= 4; id++ {
		request := any(nil)
		if id == 4 {
			request = id
		}
		run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(?, 'work', 'a1', 'p1', ?, 'p1', ?, 'done', ?)", id, now-100, request, now-10)
		run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(?, ?, 'p1', 'yes', ?)", id, id, now-40+int64(id))
		run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'p1', 'task_turn_pop', json_object('task_id', ?, 'agent', 'p1', 'to', 'a1', 'comment', ?))`, now-40+int64(id), id, id)
	}
	view := requestsViewOf(t, e, map[string]any{"decided_limit": json.Number("2")})
	decisions := view["decided"].([]map[string]any)
	if len(view["ended"].([]map[string]any)) != 1 || len(decisions) != 2 || view["decided_more"] != true || decisions[0]["task"].(map[string]any)["id"] != int64(3) {
		t.Fatalf("page: %+v", view)
	}
}

func TestDecisionOnAnotherPersonsRequestKeepsItsNewFlag(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'theirs', 'a1', 'p2', ?, 'p2', 1, 'done', ?)", now-100, now-10)
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p1', 'yes', ?)", now-50)
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'p1', 'task_turn_pop', '{"task_id":1,"agent":"p1","to":"a1","comment":1}')`, now-50)
	view := requestsViewOf(t, e, nil)
	decisions := view["decided"].([]map[string]any)
	if len(view["ended"].([]map[string]any)) != 0 || len(decisions) != 1 || decisions[0]["new"] != true {
		t.Fatalf("another person's request: %+v", view)
	}
}

func TestRequestWithOnlyDraftsLeftIsEnded(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request, done_evidence, done_at) VALUES(1, 'request', 'a1', 'p1', ?, 'p1', 1, 'done', ?)", now-30, now-10)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(2, 'draft', 'a2', 'a1', ?, 1)", now-20)
	view := requestsViewOf(t, e, nil)
	if len(view["in_progress"].([]map[string]any)) != 0 || len(view["ended"].([]map[string]any)) != 1 {
		t.Fatalf("drafts hold no work: %+v", view)
	}
	run(t, e, "UPDATE tasks SET queued_by='a1', queued_at=? WHERE id=2", now-5)
	view = requestsViewOf(t, e, nil)
	if len(view["in_progress"].([]map[string]any)) != 1 || len(view["ended"].([]map[string]any)) != 0 {
		t.Fatalf("queued draft: %+v", view)
	}
	run(t, e, "UPDATE tasks SET queued_by=NULL, queued_at=NULL WHERE id=2")
	run(t, e, "UPDATE tasks SET discarded_by='a2', discarded_at=?, discard_reason='unused' WHERE id=2", now-1)
	view = requestsViewOf(t, e, nil)
	ended := view["ended"].([]map[string]any)
	if len(ended) != 1 || ended[0]["at"] != ts(now-10) || ended[0]["line"] != "done" {
		t.Fatalf("an unused draft changed the ending: %+v", ended)
	}
}
