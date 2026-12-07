package reads

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestATaskGetCarriesItsLinesWhoCoversEachAndWhatNoneCovers(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task) VALUES(1, 'story', 'amy', 'p1', 1, NULL), "+
		"(2, 'a', 'bob', 'amy', 1, 1), (3, 'b', 'bob', 'amy', 1, 1), (4, 'c', 'bob', 'amy', 1, 1), (5, 'gone', 'bob', 'amy', 1, 1), (6, 'moved', 'bob', 'amy', 1, NULL)")
	run(t, e, "UPDATE tasks SET discarded_by = 'amy' WHERE id = 5")
	// Lines 1, 2 and 4; 3 was dropped. T2 covers 1 and 4, T3 covers 1, T4 none; the discarded T5 and T6, which left, cover 2.
	run(t, e, "INSERT INTO task_lines(task_id, n, text, at) VALUES(1, 1, 'one', 1), (1, 2, 'two', 1), (1, 3, NULL, 1), (1, 4, 'four', 1)")
	run(t, e, "INSERT INTO task_covers(task_id, line_task, n) VALUES(2, 1, 1), (2, 1, 4), (3, 1, 1), (5, 1, 2), (6, 1, 2), (2, 1, 3)")
	g := taskDetail(t, e, 1)
	lines, _ := json.Marshal(g["lines"])
	if string(lines) != `[{"covered_by":[2,3],"n":1,"state":"not_started","text":"one"},{"covered_by":[],"n":2,"state":"not_started","text":"two"},{"covered_by":[2],"n":4,"state":"not_started","text":"four"}]` {
		t.Fatalf("%s", lines)
	}
	if fmt.Sprint(g["uncovered"]) != "[2]" {
		t.Fatalf("%v", g["uncovered"])
	}
	var got []string
	for _, s := range g["subtasks"].([]any) {
		k := s.(map[string]any)
		got = append(got, fmt.Sprintf("T%v %v %v", k["id"], k["covers"], k["covers_none"]))
	}
	if fmt.Sprint(got) != "[T2 [1 4] false T3 [1] false T4 [] true T5 [] false]" {
		t.Fatalf("each sub-task's covers, and the open one covering none marked: %v", got)
	}
	if g := taskDetail(t, e, 6); g["lines"] != nil || g["uncovered"] != nil {
		t.Fatal("a task with no lines reads as before")
	}
	if subs := taskDetail(t, e, 2)["subtasks"].([]any); len(subs) != 0 {
		t.Fatal(subs)
	}
}

func TestTheHistoryKeepsLinesAndCovers(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 't', 'bob', 'amy', 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'amy', 'task_new', '{"task_id": 1, "owner": "bob", "lines": ["a", "b"], "covers": "2"}'), `+
		`(2, 'amy', 'edit_task', '{"task_id": 1, "lines": [{"n": 2, "old": "b", "new": ""}, {"n": 3, "old": "", "new": "c"}], "covers": {"old": "2", "new": "1, 3"}}')`)
	got, err := e.taskHistory(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, r := range got.(map[string]any)["rows"].([]any) {
		m := r.(map[string]any)
		if f := m["field"]; f == "line" || f == "covers" {
			rows = append(rows, fmt.Sprintf("%v %q->%q", f, m["was"], m["now"]))
		}
	}
	want := `[covers "2"->"1, 3" line ""->"3. c" line "2. b"->"" covers ""->"2" line ""->"2. b" line ""->"1. a"]`
	if fmt.Sprint(rows) != want {
		t.Fatalf("%v", rows)
	}
}

func TestEachLineIsNotStartedAnsweredOrOpen(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, done_evidence) VALUES(1, 'story', 'amy', 'p1', 1, NULL, NULL), "+
		"(2, 'a', 'bob', 'amy', 1, 1, 'built'), (3, 'b', 'bob', 'amy', 1, 1, NULL)")
	// T2, done, covers 1 and 2 and answered 1; T3, open, covers 3; nobody covers 4.
	run(t, e, "INSERT INTO task_lines(task_id, n, text, at) VALUES(1, 1, 'one', 1), (1, 2, 'two', 1), (1, 3, 'three', 1), (1, 4, 'four', 1)")
	run(t, e, "INSERT INTO task_covers(task_id, line_task, n) VALUES(2, 1, 1), (2, 1, 2), (3, 1, 3)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'bob', 'mark_task_done', '{"task_id": 2, "answers": [{"n": 1, "kind": "test", "name": "TestOne", "file": "a_test.go", "sha": "abc"}]}'), `+
		`(2, 'lander', 'mark_task_done', '{"task_id": 2}')`)
	var got []string
	for _, l := range taskDetail(t, e, 1)["lines"].([]any) {
		m := l.(map[string]any)
		a, _ := json.Marshal(m["answer"])
		got = append(got, fmt.Sprintf("%v %v %s", m["n"], m["state"], a))
	}
	want := `[1 answered {"file":"a_test.go","kind":"test","n":1,"name":"TestOne","sha":"abc","task":2} 2 open null 3 not_started null 4 not_started null]`
	if fmt.Sprint(got) != want {
		t.Fatalf("%v", got)
	}
	if own, _ := json.Marshal(taskDetail(t, e, 2)["answers"]); string(own) != `[{"file":"a_test.go","kind":"test","n":1,"name":"TestOne","sha":"abc","task":2}]` {
		t.Fatalf("the sub-task shows its own answers: %s", own)
	}
	note, err := db.OpenLinesNote(e.DB, 1, 3)
	if err != nil || note != "\nT1's done line 2 is open: every sub-task covering it is done and none answered it" {
		t.Fatalf("%q %v", note, err)
	}
	if note, _ := db.OpenLinesNote(e.DB, 2, 3); note != "" {
		t.Fatalf("not its sub-task: %q", note)
	}
}

// taskDetail is task.get of task tid as the founder reads it.
func taskDetail(t *testing.T, e *Env, tid int64) map[string]any {
	t.Helper()
	got, err := e.taskGet(nil, map[string]any{"task": json.Number(itoa(tid))})
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)
}
