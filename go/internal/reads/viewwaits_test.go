package reads

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

// An idle agent whose held tasks all wait names the first task they wait on, its holder and how many more; one held task that does not
// wait, a working agent or nothing held names none. A turn on its task, the founder's too, is what that task waits on.
func TestAgentViewSaysWhatItsHeldTasksWaitOn(t *testing.T) {
	t.Parallel()
	waits := func(t *testing.T, e *Env, agent string) string {
		t.Helper()
		w, _ := viewOfAgent(t, e, agent)["waits_on"].(map[string]any)
		if w == nil {
			return "<nil>"
		}
		delete(w, "tasks") // TestAgentViewListsEveryTaskItWaitsOn
		delete(w, "founder")
		return fmt.Sprint(w)
	}
	setup := func(t *testing.T) (*Env, string, string) {
		e := testEnv(t)
		addAgent(t, e, "bob", "")
		addAgent(t, e, "amy", "")
		bob, amy := teamtest.Key(t, e.Home, "bob"), teamtest.Key(t, e.Home, "amy")
		run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle', 'status', json_object('state', 'idle')), 0)`, bob, bob)
		// 1 is bob's current task, doing; 2 and 3 are amy's, 4 is the gate's.
		run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', ?, 'p1', 1, 'p1'), "+
			"(2, 'b', ?, 'p1', 1, 'p1'), (3, 'c', ?, 'p1', 1, 'p1'), (4, 'd', 'gate', 'p1', 1, 'p1')", bob, amy, amy)
		run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
		return e, bob, amy
	}

	e, bob, amy := setup(t)
	if got := waits(t, e, bob); got != "<nil>" {
		t.Fatalf("a held task that waits on nothing: %s", got)
	}
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1)")
	if got, want := waits(t, e, bob), "map[holder:"+amy+" more:0 task:2]"; got != want {
		t.Fatalf("one blocker: %s, want %s", got, want)
	}
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 3, 1), (1, 4, 1)")
	if got, want := waits(t, e, bob), "map[holder:"+amy+" more:2 task:2]"; got != want {
		t.Fatalf("three blockers: %s, want %s", got, want)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id IN (2, 3)")
	if got := waits(t, e, bob); got != "map[holder:<nil> more:0 task:4]" {
		t.Fatalf("a blocker no agent holds: %s", got)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(5, 'e', ?, 'p1', 1, 'p1')", bob)
	if got := waits(t, e, bob); got != "<nil>" {
		t.Fatalf("another held task that does not wait: %s", got)
	}
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(5, 1, 'p1', 'look', ?, 1)", bob)
	if got := waits(t, e, bob); got != "map[holder:<nil> more:1 task:4]" {
		t.Fatalf("a founder's turn on the other: %s", got)
	}
	run(t, e, `UPDATE agent_view SET view = json_set(view, '$.status.state', 'running')`)
	if got := waits(t, e, bob); got != "<nil>" {
		t.Fatalf("a working agent: %s", got)
	}

	e, bob, _ = setup(t)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'look', ?, 1)", bob)
	if got := waits(t, e, bob); got != "map[holder:p1 more:0 task:1]" {
		t.Fatalf("the founder's turn: %s", got)
	}

	e, bob, amy = setup(t)
	// bob's child 7 is amy's draft with no turn on it: nothing asks for its Run, so it waits on no one.
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task) VALUES(7, 'g', ?, ?, 1, 1)", amy, bob)
	if got := waits(t, e, bob); got != "map[holder:<nil> more:0 task:7]" {
		t.Fatalf("a draft child: %s", got)
	}
	// amy acts on bob's 1 as a turn, and it waits on her draft: her own 2 and 3 wait on nothing.
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, ?, 'look', ?, 1)", amy, bob)
	if got, want := waits(t, e, bob), "map[holder:"+amy+" more:0 task:1]"; got != want {
		t.Fatalf("amy's turn on bob's task: %s, want %s", got, want)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id IN (2, 3)")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle'), 0)`, amy, amy)
	if got := waits(t, e, amy); got != "map[holder:<nil> more:0 task:7]" {
		t.Fatalf("the turn's agent waits on what the task waits on: %s", got)
	}
	run(t, e, `UPDATE agent_view SET view = json_set(view, '$.state', 'running') WHERE agent = ?`, amy)
	if got := waits(t, e, amy); got != "<nil>" {
		t.Fatalf("a view stored with no status works by its state: %s", got)
	}

	e, bob, amy = setup(t)
	// bob's own child 6 waits on amy's 2: the child names no one, what it waits on is counted.
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, parent_task) VALUES(6, 'f', ?, ?, 1, ?, 1)", bob, bob, bob)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(6, 2, 1)")
	if got, want := waits(t, e, bob), "map[holder:"+amy+" more:0 task:2]"; got != want {
		t.Fatalf("a child of its own that waits: %s, want %s", got, want)
	}
	if got := waits(t, e, amy); got != "<nil>" {
		t.Fatalf("nothing held waits: %s", got)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id IN (1, 2, 3, 6)")
	if got := waits(t, e, bob); got != "<nil>" {
		t.Fatalf("nothing held: %s", got)
	}
}

func TestLaterFiltersWaitsAndTaskStatusWithoutReleasingBlockers(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle', 'status', json_object('state', 'waiting', 'reason', 'task', 'text', 'waiting on later and other', 'tasks', json_array(2, 3))), 0)`, bob, bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'mine', ?, 'p1', 1, 'p1', 1), (2, 'later', 'amy', 'amy', 1, 'amy', 1), (3, 'other', 'amy', 'amy', 1, 'amy', 1)", bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (1, 3, 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(2, 1, 'p1', 'look', 'amy', 1)")
	until := stamp(time.Now().Add(time.Hour).Unix())
	deferNav(t, e, `{"task:2": {"until": "`+until+`"}}`)
	view := viewOfAgent(t, e, bob)
	if got := fmt.Sprint(view["waits_on"].(map[string]any)["tasks"]); !strings.Contains(got, "task:3") || strings.Contains(got, "task:2") {
		t.Fatalf("mixed waits: %s", got)
	}
	if got := fmt.Sprint(view["status"].(map[string]any)["tasks"]); got != "[3]" {
		t.Fatalf("mixed status tasks: %s", got)
	}
	if got := view["status"].(map[string]any)["text"]; got != "waiting on tasks" {
		t.Fatalf("mixed status text: %v", got)
	}
	if got, err := db.TaskWaitsOn(e.DB, 1); err != nil || !slices.Equal(got, []int64{2, 3}) {
		t.Fatalf("blocking changed: %v, %v", got, err)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x' WHERE id = 3")
	run(t, e, `UPDATE agent_view SET view = json_set(view, '$.status.tasks', json_array(2)) WHERE agent = ?`, bob)
	view = viewOfAgent(t, e, bob)
	if view["waits_on"] != nil {
		t.Fatalf("only Later wait: %v", view["waits_on"])
	}
	st := view["status"].(map[string]any)
	if st["state"] != "idle" || st["reason"] != "none" || fmt.Sprint(st["tasks"]) != "[]" {
		t.Fatalf("only Later status: %v", st)
	}
	deferNav(t, e, `{"task:2": {"until": "`+stamp(time.Now().Add(-time.Minute).Unix())+`"}}`)
	view = viewOfAgent(t, e, bob)
	if view["waits_on"] == nil || view["status"].(map[string]any)["reason"] != "task" {
		t.Fatalf("expired Later did not restore wait: %v", view)
	}
}

// waits_on lists every waited task once with the state its row draws, who acts on it and the agent's own task it holds up, and says
// whether a person must act on any: here a lead's story waits on three drafts and its other task on one queued at the lander.
func TestAgentViewListsEveryTaskItWaitsOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	for _, name := range []string{"lead", "lander", "town"} {
		addAgent(t, e, name, "")
	}
	lead, lander, town := teamtest.Key(t, e.Home, "lead"), teamtest.Key(t, e.Home, "lander"), teamtest.Key(t, e.Home, "town")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle'), 0)`, lead, lead)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, parent_task) VALUES(19, 'story', ?, 'p1', 1, 'p1', NULL), "+
		"(62, 'film', ?, ?, 1, NULL, 19), (63, 'numbers', ?, ?, 1, NULL, 19), (64, 'people', ?, ?, 1, NULL, 19), "+
		"(61, 'limit', ?, 'p1', 1, 'p1', NULL), (70, 'reads', ?, 'p1', 1, 'p1', NULL)",
		lead, town, lead, town, lead, town, lead, lander, lead)
	// 62 blocks both of the lead's tasks: it is listed once, for the first.
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(19, 62, 1), (19, 63, 1), (19, 64, 1), (70, 61, 1), (70, 62, 1)")
	const onPerson, onAgents = true, false
	check := func(when string, founder bool, want ...string) {
		t.Helper()
		w := viewOfAgent(t, e, lead)["waits_on"].(map[string]any)
		var got []string
		for _, x := range w["tasks"].([]any) {
			m := x.(map[string]any)
			got = append(got, fmt.Sprint(m["task"], " ", m["state"], " ", m["acting"], " for ", m["for"]))
		}
		if !slices.Equal(got, want) || w["founder"] != founder {
			t.Fatalf("%s: %q, founder %v; want %q, founder %v", when, got, w["founder"], want, founder)
		}
	}
	check("three drafts with no turn and a queued task", onAgents, "62 draft <nil> for 19", "63 draft <nil> for 19", "64 draft <nil> for 19", "61 queued "+lander+" for 70")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(63, 1, 'p1', 'run it?', ?, 1)", lead)
	check("the founder's turn on a draft", onPerson, "62 draft <nil> for 19", "63 draft p1 for 19", "64 draft <nil> for 19", "61 queued "+lander+" for 70")
	run(t, e, "DELETE FROM task_turns")

	run(t, e, "UPDATE tasks SET queued_by = 'p1', sent_at = 1 WHERE id IN (62, 63, 64)")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'WORKING', 0, 62), (?, 'WORKING', 0, 61)", town, lander)
	run(t, e, "INSERT INTO events(ts, kind, agent, payload) VALUES(1, 'task_begin', ?, '{\"task_id\": 62}'), (1, 'task_begin', ?, '{\"task_id\": 61}')", town, lander)
	run(t, e, `INSERT INTO meta(name, value, updated) VALUES('taskhold:61', '{"on": "owner", "why": "its agent is off", "since": 1}', 1)`)
	check("only agents act", onAgents, "62 doing "+town+" for 19", "63 queued "+town+" for 19", "64 queued "+town+" for 19", "61 blocked "+lander+" for 70")

	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(63, 1, 'p2', 'look', ?, 1), (64, 1, ?, 'look', ?, 1)", town, lander, town)
	check("another person's turn on one", onPerson, "62 doing "+town+" for 19", "63 waiting p2 for 19", "64 queued "+lander+" for 19", "61 blocked "+lander+" for 70")

	run(t, e, "DELETE FROM task_turns")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, kind, body, state) VALUES(900, 1, ?, 'p1', 'ask', 'which?', 'queued')", town)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(62, 900)")
	check("an ask to the owner on one", onPerson, "62 waiting "+town+" for 19", "63 queued "+town+" for 19", "64 queued "+town+" for 19", "61 blocked "+lander+" for 70")
}

// A waited task is omitted while put off and returns when its time or after-task deferral ends.
func TestAWaitedTaskPutOffIsHidden(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle'), 0)`, bob, bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'a', ?, 'p1', 1, 'p1'), (2, 'b', ?, 'p1', 1, 'p1')", bob, bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 1)", bob)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'look', ?, 1)", bob)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 1)")
	waits := func(when string) bool {
		t.Helper()
		w, ok := viewOfAgent(t, e, bob)["waits_on"].(map[string]any)
		if !ok {
			return false
		}
		tasks := w["tasks"].([]any)
		if len(tasks) != 1 {
			t.Fatalf("%s: %v", when, tasks)
		}
		return true
	}
	if got := waits("not put off"); !got {
		t.Fatalf("not put off: %v", got)
	}
	until := stamp(time.Now().Add(time.Hour).Unix())
	deferNav(t, e, `{"task:1": {"until": "`+until+`"}}`)
	if got := waits("until"); got {
		t.Fatalf("put off to a time: %v", got)
	}
	deferNav(t, e, `{"task:1": {"until": "`+stamp(time.Now().Add(-time.Minute).Unix())+`"}}`)
	if got := waits("time passed"); !got {
		t.Fatalf("its time passed: %v", got)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(9, 'other', 'amy', 'p1', 1, 'p1')")
	deferNav(t, e, `{"task:1": {"after_task": 9}}`)
	if got := waits("after task"); got {
		t.Fatalf("put off to a task's end: %v", got)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'x', done_at = 5 WHERE id = 9")
	if got := waits("task done"); !got {
		t.Fatalf("its task done: %v", got)
	}
	// a comment's ask on it too: the task is put off only while both are
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, ?, '@human is it right?', 30)", bob)
	run(t, e, "INSERT INTO board_requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 30, ?, 'p1', '@human is it right?', 'queued', 7, 1)", bob)
	deferNav(t, e, `{"task:1": {"until": "`+until+`"}}`)
	if got := waits("its comment asks"); !got {
		t.Fatalf("a comment on it still asks: %v", got)
	}
	deferNav(t, e, `{"task:1": {"until": "`+until+`"}, "comment:7": {"after_task": 1}}`)
	if got := waits("both put off"); got {
		t.Fatalf("both put off: %v", got)
	}
}
