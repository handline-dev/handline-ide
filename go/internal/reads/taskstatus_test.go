package reads

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestEachTaskIsServedWithItsStateAndReason(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.Delivery = wallDelivery{}
	const tasks = "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, delivered_at, done_evidence, done_at, " +
		"discarded_by, discard_reason, discarded_at) VALUES "
	for _, v := range []sqltext.SQL{
		"(1, 'draft', 'bob', 'amy', 1, NULL, NULL, NULL, NULL, NULL, NULL, NULL)",
		"(2, 'queued', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
		"(3, 'doing', 'bob', 'amy', 1, 'amy', 2, NULL, NULL, NULL, NULL, NULL)",
		"(4, 'mine', 'p1', 'amy', 1, 'amy', 2, NULL, NULL, NULL, NULL, NULL)",
		"(6, 'done', 'bob', 'amy', 1, 'amy', 2, 'x', 4, NULL, NULL, NULL)",
		"(7, 'discarded', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, 'amy', 'dup', 4)",
		"(8, 'blocked', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
		"(9, 'asks', 'bob', 'amy', 1, 'amy', 2, NULL, NULL, NULL, NULL, NULL)",
		"(10, 'cap', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
		"(11, 'wall', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
		"(12, 'busy', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
		"(13, 'ready', 'bob', 'amy', 1, 'amy', NULL, NULL, NULL, NULL, NULL, NULL)",
	} {
		run(t, e, tasks+v)
	}
	run(t, e, "UPDATE tasks SET sent_at = 2 WHERE id IN (3, 4, 9)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('bob', 'IDLE', 1, 3)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(8, 3, 1792000000)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1792000000, 'bob', 'p1', 'ok?', 'queued', 'ask', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(9, 1)")
	for tid, rec := range map[int]string{
		10: `{"why": "waiting for a slot on a (2 of 2 mid-turn)", "on": "full", "able": false, "since": 1792000000}`,
		11: `{"why": "waiting for a's 5h window (100%, rolls over 04:00)", "on": "wall", "able": false, "since": 1792000000}`,
		12: `{"why": "bob is mid-turn", "on": "owner", "able": false, "since": 1792000000}`,
		13: fmt.Sprintf(`{"why": %q, "on": "owner", "able": true, "since": 1792000000}`, states.Ready),
	} {
		run(t, e, "INSERT INTO meta(name, value, updated) VALUES(?, ?, 0)", fmt.Sprintf("taskhold:%d", tid), rec)
	}
	since := ts(int64(1792000000))
	for _, c := range []struct {
		id                  int64
		state, reason, text string
		until, since        any
		tasks               []int64
	}{
		{1, "waiting", "opener", "draft: amy has not queued it", nil, ts(int64(1)), nil},
		{2, "preparing", "work", "bob gets it at the next tick", nil, ts(int64(1)), nil},
		{3, "running", "turn", "bob has it", nil, ts(int64(2)), nil},
		{4, "running", "turn", "yours to do", nil, ts(int64(1)), nil}, // held by the founder, asking them nothing
		{6, "done", "done", "done", nil, ts(int64(4)), nil},
		{7, "done", "discarded", "discarded: dup", nil, ts(int64(4)), nil},
		{8, "waiting", "task", "blocked by T3", nil, since, []int64{3}},
		{9, "waiting", "you", "needs you", nil, since, nil},
		{10, "stopped", "full", "waiting for a slot on a (2 of 2 mid-turn)", nil, since, nil},
		{11, "stopped", "wall", "waiting for a's 5h window (100%, rolls over 04:00)", ts(int64(1700)), since, nil},
		{12, "waiting", "owner", "bob is mid-turn", nil, since, nil},
		{13, "preparing", "work", "bob gets it at the next tick", nil, since, nil},
	} {
		task, _ := clockOf(t, e, c.id)
		want := map[string]any{"state": c.state, "reason": c.reason, "text": c.text, "until": c.until, "since": c.since, "tasks": c.tasks}
		if c.tasks == nil {
			want["tasks"] = []int64{}
		}
		if !reflect.DeepEqual(task["status"], want) {
			t.Errorf("T%d: %v; want %v", c.id, task["status"], want)
		}
	}
}

// A draft's status names its opener by name, never by key: an agent by its name, a person by theirs or their handle, and one with
// neither, or an agent no longer known, as its opener.
func TestADraftNamesItsOpenerByName(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '/shop', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(7, 5, 'lead', 'p1', 0)")
	run(t, e, "INSERT INTO people(id, display_name, handle, role, created_at) VALUES(2, 'Kim', NULL, 'member', 0), (3, '', NULL, 'member', 0), (4, '', 'jo', 'member', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'a7', 'a7', 1), (2, 'b', 'a7', 'p2', 1), (3, 'c', 'a7', 'p3', 1), "+
		"(4, 'd', 'a7', 'p4', 1), (5, 'e', 'a7', 'a9', 1)")
	for id, want := range map[int64]string{1: "draft: lead has not queued it", 2: "draft: Kim has not queued it", 3: "draft: its opener has not queued it",
		4: "draft: @jo has not queued it", 5: "draft: its opener has not queued it"} {
		task, _ := clockOf(t, e, id)
		if got := task["status"].(map[string]any)["text"]; got != want {
			t.Errorf("T%d: %v; want %q", id, got, want)
		}
	}
}

// A task says its agent by name, and while that agent's machine cannot run it, that it waits on that machine.
func TestATaskNamesItsAgentAndSaysItWaitsOnItsMachine(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '/shop', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(7, 5, 'lead', 'p1', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, delivered_at, sent_at) VALUES"+
		"(1, 'doing', 'a7', 'amy', 1, 'amy', 2, 2), (2, 'queued', 'a7', 'amy', 1, 'amy', NULL, NULL)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a7', 'IDLE', 1, 1)")
	text := func(id int64) string {
		task, _ := clockOf(t, e, id)
		return fmt.Sprint(task["status"].(map[string]any)["state"], ": ", task["status"].(map[string]any)["text"])
	}
	if got := text(1); got != "running: lead has it" {
		t.Fatalf("T1: %s", got)
	}
	if got := text(2); got != "preparing: lead gets it at the next tick" {
		t.Fatalf("T2: %s", got)
	}
	e.AgentAway = func(agent string) string {
		if agent == "a7" {
			return "MacBook Air is offline since 00:54"
		}
		return ""
	}
	for _, id := range []int64{1, 2} {
		if got := text(id); got != "waiting: lead waits: MacBook Air is offline since 00:54" {
			t.Fatalf("T%d away: %s", id, got)
		}
	}
}
