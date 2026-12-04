package reads

import (
	"encoding/json"
	"testing"
)

// A gate task shows what it watches and, open, its status says so; once open it carries its result.
func TestAGateTaskShowsItsWatchAndIsRunningWhileItWatches(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, watch_vendor, watch_target, watch_until, watch_label) "+
		"VALUES(1, 'wait for CI', 'gate', 'bob', 1, 'bob', 2, 'github', 'o/r#412', 'ci', 'PR #412 CI')")
	get := func() map[string]any {
		t.Helper()
		got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(got)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	task := get()
	w, _ := task["watch"].(map[string]any)
	st, _ := task["status"].(map[string]any)
	if x := expectedOf(t, e, 1, 2000); x != nil {
		t.Fatalf("a gate has no expected time: %v", x)
	}
	if task["state"] != "doing" || w["vendor"] != "github" || w["target"] != "o/r#412" || w["until"] != "ci" || w["label"] != "PR #412 CI" ||
		w["result"] != nil || st["state"] != "running" || st["reason"] != "watch" || st["text"] != "watching PR #412 CI" {
		t.Fatalf("%v", task)
	}
	run(t, e, "UPDATE tasks SET watch_error = 'gh: HTTP 502' WHERE id = 1")
	if st, _ := get()["status"].(map[string]any); st["text"] != "watching PR #412 CI - last read failed: gh: HTTP 502" {
		t.Fatalf("%v", st)
	}
	run(t, e, "UPDATE tasks SET done_evidence = 'ci passed', done_at = 3, watch_result = 'passed' WHERE id = 1")
	if w, _ := get()["watch"].(map[string]any); w["result"] != "passed" || w["closes"] != nil {
		t.Fatalf("%v", w)
	}
}

// A gate asked to close its task names that task, and while it has passed and the close still waits its status says so, in the gate's
// own words and not as a read that failed.
func TestAGateThatClosesATaskNamesItAndSaysWhenTheCloseWaits(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(9, 'ship', 'bob', 'p1', 1, 'p1')")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at, watch_vendor, watch_target, watch_until, watch_label, "+
		"watch_closes, watch_error) VALUES(10, 'T9 waits on PR #412 to land, then is done', 'gate', 'bob', 1, 'bob', 2, 'github', 'o/r#412', 'landed', "+
		"'PR #412 to land', 9, 'passed, merged 0a1b2c3; not closing T9 yet: git fetch timed out after 1m0s')")
	task := taskRead(t, e, 10)
	w, _ := task["watch"].(map[string]any)
	st, _ := task["status"].(map[string]any)
	if w["until"] != "landed" || w["closes"] != float64(9) || w["result"] != nil ||
		st["text"] != "watching PR #412 to land - passed, merged 0a1b2c3; not closing T9 yet: git fetch timed out after 1m0s" {
		t.Fatalf("%v", task)
	}
}

// A lease's gate watches nothing: its status is its title.
func TestALeaseGateSaysWhatItWaitsFor(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'T9 waits on a simulator', 'gate', 'a2', 1, 'a2', 2)")
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var task map[string]any
	json.Unmarshal(b, &task)
	if st, _ := task["status"].(map[string]any); task["watch"] != nil || st["reason"] != "watch" || st["text"] != "T9 waits on a simulator" {
		t.Fatalf("%v", task)
	}
}

// A task waiting on a lease's gate waits on the gate, not on the founder: neither is the founder's to act on.
func TestALeaseGateIsNotTheFoundersToAnswer(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(9, 'ship', 'a2', 'p1', 1, 'p1')")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, sent_at) VALUES(10, 'T9 waits on a simulator', 'gate', 'a2', 2, 'a2', 2, 2)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(9, 10, 2)")
	for _, id := range []int64{9, 10} {
		if task, _ := clockOf(t, e, id); task["waiting"] != nil && task["waiting"].(map[string]any)["on"] == "founder" {
			t.Errorf("T%d waits on the founder: %v", id, task["waiting"])
		}
	}
	if c := requestsViewOf(t, e, nil)["counts"].(map[string]any); c["turn"] != 0 {
		t.Fatalf("the founder's turn: %v", c)
	}
}
