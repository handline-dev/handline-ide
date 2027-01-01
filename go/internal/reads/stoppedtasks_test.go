package reads

import (
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

type stoppedTaskFake struct {
	Delivery
	task, since int64
}

func (f stoppedTaskFake) StoppedTask(db.Q, string, int64) (int64, int64, error) {
	return f.task, f.since, nil
}

func oneStoppedTask(tasks []stoppedTaskDue) int64 {
	if len(tasks) == 0 {
		return 0
	}
	if len(tasks) != 1 {
		return -1
	}
	return tasks[0].task
}

func TestStoppedTaskDecisionWaitsForContactActivity(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since, evidence) VALUES(1, 1, 'lead', 'daemon', 1000, ?)", db.StoppedTurnPrefix+agent)
	roster, err := team.ReadTeam(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ now, want int64 }{{2799, 0}, {2800, 1}} {
		tasks, err := e.stoppedTasksDue(agent, roster, tc.now)
		if err != nil || oneStoppedTask(tasks) != tc.want {
			t.Fatalf("at %d: %v %v", tc.now, tasks, err)
		}
	}
	if _, err := db.AddEventAt(e.DB, 2000, "lead", "comment_add", db.KV{K: "task_id", V: 1}); err != nil {
		t.Fatal(err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 3799); err != nil || len(tasks) != 0 {
		t.Fatalf("contact activity did not reset the clock: %v %v", tasks, err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 3800); err != nil || oneStoppedTask(tasks) != 1 {
		t.Fatalf("contact activity deadline: %v %v", tasks, err)
	}
	if _, err := db.AddEventAt(e.DB, 3700, "lead", "task_timeout_exceeded", db.KV{K: "task_id", V: 1}); err != nil {
		t.Fatal(err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 3800); err != nil || oneStoppedTask(tasks) != 1 {
		t.Fatalf("a daemon event delayed the decision: %v %v", tasks, err)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'blocker', ?, 'p1', 1, 'p1')", agent)
	if err := db.AddBlock(e.DB, 1, 2); err != nil {
		t.Fatal(err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 5000); err != nil || len(tasks) != 0 {
		t.Fatalf("blocked task has a restart decision: %v %v", tasks, err)
	}
}

func TestStoppedTaskAppearsInTheOwnerRequests(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	run(t, e, "UPDATE agent_state SET state = 'IDLE' WHERE agent = ?", agent)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since, evidence) VALUES(1, 1, 'lead', 'daemon', ?, ?)", db.Now()-1801, db.StoppedTurnPrefix+agent)
	rows := stoppedRows(t, e, nil, nil)
	if len(rows) != 1 || rows[0]["source"] != "stopped_agent" || rows[0]["agent"] != agent {
		t.Fatalf("stopped task row: %v", rows)
	}
}

func TestStoppedAgentRowsIncludeEveryOverdueContactTurn(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'two', ?, 'p1', 1, 'p1'), (3, 'three', ?, 'p1', 1, 'p1')", agent, agent)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since, evidence) VALUES(1, 1, 'lead', 'daemon', 3000, ?), (2, 1, 'lead', 'daemon', 1000, ?), (3, 1, 'lead', 'daemon', 1500, ?)", db.StoppedTurnPrefix+agent, db.StoppedTurnPrefix+agent, db.StoppedTurnPrefix+agent)
	roster, err := team.ReadTeam(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := e.stoppedTasksDue(agent, roster, 4000)
	if err != nil || !slices.Equal(tasks, []stoppedTaskDue{{task: 2, since: 1000}, {task: 3, since: 1500}}) {
		t.Fatalf("due tasks %v: %v", tasks, err)
	}
}

func TestStoppedRowDatesOnlyItsVisibleTasks(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	run(t, e, "UPDATE agent_state SET state = 'IDLE' WHERE agent = ?", agent)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'two', ?, 'p1', 1, 'p1')", agent)
	now := db.Now()
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since, evidence) VALUES(1, 1, 'lead', 'daemon', ?, ?), (2, 1, 'lead', 'daemon', ?, ?)", now-5000, db.StoppedTurnPrefix+agent, now-2000, db.StoppedTurnPrefix+agent)
	offline := []map[string]any{{"offline_device": map[string]any{"tasks": []map[string]any{{"task": int64(1)}}}}}
	rows := stoppedRows(t, e, offline, nil)
	if len(rows) != 1 {
		t.Fatalf("rows: %v", rows)
	}
	detail := rows[0]["stopped_agent"].(map[string]any)
	if !slices.Equal(detail["tasks"].([]int64), []int64{2}) || detail["since"] != ts(now-2000) {
		t.Fatalf("visible decision: %v", detail)
	}
}

func TestRestartExcludesOnlyActiveOfflineDecisions(t *testing.T) {
	e := testEnv(t)
	e.OfflineDevices = func(*sql.DB, string) ([]map[string]any, error) {
		return []map[string]any{{"kind": "offline_device", "id": "device@1", "task": nil, "agent": nil, "title": "offline", "need": NeedDecision,
			"since": stamp(time.Now().Unix() - 60), "offline_device": map[string]any{"tasks": []map[string]any{{"task": int64(1)}}}}}, nil
	}
	held, err := e.OfflineHeldForRequests()
	if err != nil || !held[1] {
		t.Fatalf("active offline decision: %v %v", held, err)
	}
	deferNav(t, e, `{"offline_device:device@1":{"until":"`+stamp(time.Now().Unix()+3600)+`"}}`)
	held, err = e.OfflineHeldForRequests()
	if err != nil || held[1] {
		t.Fatalf("deferred offline decision: %v %v", held, err)
	}
}

func TestStalledAgentUnderContactTurnUsesItsExistingStopRow(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, pushed_by, since, evidence) VALUES(1, 1, 'lead', 'daemon', ?, ?)", db.Now()-1801, db.StoppedTurnPrefix+agent)
	if rows := stoppedRows(t, e, nil, nil); len(rows) != 1 || rows[0]["agent"] != agent {
		t.Fatalf("missing stall row: %v", rows)
	}
	e.AgentAway = func(string) string { return "offline" }
	if rows := stoppedRows(t, e, nil, nil); len(rows) != 0 {
		t.Fatalf("offline agent has a restart row: %v", rows)
	}
}

func TestStoppedContactGoesDirectlyToOwner(t *testing.T) {
	e, agent := stoppedFixture(t, "stuck", 0)
	e.Delivery = stoppedTaskFake{task: 1, since: 1000}
	roster, err := team.ReadTeam(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 2799); err != nil || len(tasks) != 0 {
		t.Fatalf("too early: %v %v", tasks, err)
	}
	if tasks, err := e.stoppedTasksDue(agent, roster, 2800); err != nil || oneStoppedTask(tasks) != 1 {
		t.Fatalf("contact has no lead to ask: %v %v", tasks, err)
	}
}
