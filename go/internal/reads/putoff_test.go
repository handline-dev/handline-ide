package reads

import (
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
)

// A task the founder put off reads as later, with its Later, in its waiting and its status, and as theirs again once the Later ends.
func TestATaskPutOffReadsAsLaterUntilItComesBack(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'a', 'bob', 'bob', 1, 'bob', 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'look', 'bob', 1)")
	read := func() (any, any, string) {
		t.Helper()
		task := taskDetail(t, e, 1)
		w, st := task["waiting"].(map[string]any), task["status"].(map[string]any)
		return w["on"], st["reason"], fmt.Sprint(w["later"])
	}
	if on, reason, _ := read(); on != "founder" || reason != "you" {
		t.Fatalf("not put off: on %v, reason %v", on, reason)
	}
	until := stamp(time.Now().Add(time.Hour).Unix())
	deferNav(t, e, `{"task:1": {"until": "`+until+`"}}`)
	if on, reason, later := read(); on != "later" || reason != "later" || later != "map[until:"+until+"]" {
		t.Fatalf("put off: on %v, reason %v, later %s", on, reason, later)
	}
	if until := taskDetail(t, e, 1)["status"].(map[string]any)["until"]; until == nil {
		t.Fatal("put off to a time, the status says until when")
	}
	deferNav(t, e, `{"task:1": {"until": "`+stamp(time.Now().Add(-time.Minute).Unix())+`"}}`)
	if on, reason, _ := read(); on != "founder" || reason != "you" {
		t.Fatalf("its time passed: on %v, reason %v", on, reason)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(9, 'other', 'amy', 'p1', 1, 'p1')")
	deferNav(t, e, `{"task:1": {"after_task": 9}}`)
	if st := taskDetail(t, e, 1)["status"].(map[string]any); st["reason"] != "later" || fmt.Sprint(st["tasks"]) != "[9]" {
		t.Fatalf("put off to a task's end: %v", st)
	}
	run(t, e, "DELETE FROM prefs")
	run(t, e, "UPDATE task_turns SET from_at = ? WHERE task_id = 1", time.Now().Add(time.Hour).Unix())
	if on, reason, _ := read(); on != "later" || reason != "later" {
		t.Fatalf("dated ahead by its agent: on %v, reason %v", on, reason)
	}
}

// A draft waited on for its Run takes its story's Later: the story's item asks for the Run, so a story put off puts off its drafts.
func TestADraftOfAStoryPutOffTakesItsLater(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, `INSERT INTO agent_view(agent, view, updated) VALUES(?, json_object('name', ?, 'state', 'idle'), 0)`, bob, bob)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'story', 'amy', 'amy', 1, 'amy', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task) VALUES(3, 'draft', 'amy', 'amy', 2, 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'mine', ?, 'p1', 1, 'p1')", bob)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'IDLE', 0, 2)", bob)
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 3, 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'Run them?', 'amy', 1)")
	later := func(when string) any {
		t.Helper()
		tasks := viewOfAgent(t, e, bob)["waits_on"].(map[string]any)["tasks"].([]any)
		if len(tasks) != 1 || fmt.Sprint(tasks[0].(map[string]any)["task"]) != "3" {
			t.Fatalf("%s: %v", when, tasks)
		}
		return tasks[0].(map[string]any)["later"]
	}
	if got := later("story asks"); got != nil {
		t.Fatalf("its story asks: %v", got)
	}
	until := stamp(time.Now().Add(time.Hour).Unix())
	deferNav(t, e, `{"task:1": {"until": "`+until+`"}}`)
	if got := fmt.Sprint(later("story put off")); got != "map[until:"+until+"]" {
		t.Fatalf("its story put off: %s", got)
	}
	// a question on the story put off is no Run put off
	run(t, e, "DELETE FROM task_turns")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'amy', '@human what colour?', 30)")
	run(t, e, "INSERT INTO requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 30, 'amy', 'p1', '@human what colour?', 'queued', 7, 1)")
	deferNav(t, e, `{"comment:7": {"until": "`+until+`"}}`)
	if got := later("a question put off"); got != nil {
		t.Fatalf("a question on its story put off: %v", got)
	}
}
