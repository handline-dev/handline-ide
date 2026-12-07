package reads

import (
	"encoding/json"
	"fmt"
	"testing"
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
	if string(lines) != `[{"covered_by":[2,3],"n":1,"text":"one"},{"covered_by":[],"n":2,"text":"two"},{"covered_by":[2],"n":4,"text":"four"}]` {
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
