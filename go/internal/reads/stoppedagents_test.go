package reads

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
)

// stoppedFixture is one agent, owned by the viewer, stalled with a kind of stop and one open task acting on it.
func stoppedFixture(t *testing.T, kind string, tries int) (*Env, string) {
	t.Helper()
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	key := teamtest.Key(t, e.Home, "worker")
	run(t, e, "UPDATE agents SET owner = ?", e.person())
	run(t, e, "INSERT OR IGNORE INTO people(id, display_name, role, created_at) SELECT substr(?, 2), 'Founder', 'owner', 1", e.person())
	run(t, e, "INSERT OR REPLACE INTO agent_state(agent, state, updated, stop_kind, stop_tries, stop_since) VALUES(?, 'STALLED', 50, ?, ?, 40)", key, kind, tries)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'work', ?, 'p1', 1, 'p1')", key)
	return e, key
}

func stoppedRows(t *testing.T, e *Env, turn, login []map[string]any) []map[string]any {
	t.Helper()
	rows, err := e.stoppedAgentRows(turn, login)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAStoppedAgentWithWorkIsOneRow(t *testing.T) {
	t.Parallel()
	for kind, title := range map[string]string{"stuck": "lead stopped answering", "start": "lead didn't start", "wake": "lead didn't start", "handoff": "lead didn't start"} {
		e, key := stoppedFixture(t, kind, 3)
		rows := stoppedRows(t, e, nil, nil)
		if len(rows) != 1 || rows[0]["title"] != title || rows[0]["source"] != "stopped_agent" {
			t.Fatalf("%s: %v", kind, rows)
		}
		got := rows[0]["stopped_agent"].(map[string]any)
		if got["agent"] != key || got["kind"] != kind || fmt.Sprint(got["tasks"]) != "[1]" {
			t.Fatalf("%s: %v", kind, got)
		}
	}
}

func TestAStopStillBeingRetriedOrOnlyAPersonEndsHasNoRow(t *testing.T) {
	t.Parallel()
	for kind, tries := range map[string]int{"start": 2, "trust": 3, "dialog": 3, "login": 3, "model": 3} {
		e, _ := stoppedFixture(t, kind, tries)
		if rows := stoppedRows(t, e, nil, nil); len(rows) != 0 {
			t.Fatalf("%s after %d tries: %v", kind, tries, rows)
		}
	}
}

func TestAStoppedAgentWithNothingToDoHasNoRow(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]sqltext.SQL{
		"done":      "UPDATE tasks SET done_evidence = 'x'",
		"draft":     "UPDATE tasks SET queued_by = NULL",
		"discarded": "UPDATE tasks SET discarded_by = 'p1'",
	} {
		e, _ := stoppedFixture(t, "stuck", 0)
		run(t, e, change)
		if rows := stoppedRows(t, e, nil, nil); len(rows) != 0 {
			t.Fatalf("%s: %v", name, rows)
		}
	}
	e, key := stoppedFixture(t, "stuck", 0)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'first', ?, 'p1', 1, 'p1')", key)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	run(t, e, "UPDATE tasks SET owner = 'other' WHERE id = 2")
	if rows := stoppedRows(t, e, nil, nil); len(rows) != 0 {
		t.Fatalf("a blocked task does not count: %v", rows)
	}
}

func TestAStoppedAgentHeldByAnotherRowHasNone(t *testing.T) {
	t.Parallel()
	e, _ := stoppedFixture(t, "stuck", 0)
	offline := []map[string]any{{"offline_device": map[string]any{"tasks": []map[string]any{{"task": int64(1), "from": "n"}}}}}
	if rows := stoppedRows(t, e, offline, nil); len(rows) != 0 {
		t.Fatalf("offline device: %v", rows)
	}
	login := []map[string]any{{"agents": []string{e.ShownAs(e.person(), mustKey(t, e))}}}
	if rows := stoppedRows(t, e, nil, login); len(rows) != 0 {
		t.Fatalf("login: %v", rows)
	}
}

func TestAStoppedAgentOfAnotherPersonOrRunningAgainHasNoRow(t *testing.T) {
	t.Parallel()
	for _, change := range []sqltext.SQL{"UPDATE agents SET owner = 'p99'", "UPDATE agent_state SET state = 'RUNNING', stop_kind = NULL"} {
		e, _ := stoppedFixture(t, "stuck", 0)
		run(t, e, change)
		if rows := stoppedRows(t, e, nil, nil); len(rows) != 0 {
			t.Fatalf("%s: %v", change, rows)
		}
	}
}

func mustKey(t *testing.T, e *Env) string {
	t.Helper()
	return teamtest.Key(t, e.Home, "worker")
}
