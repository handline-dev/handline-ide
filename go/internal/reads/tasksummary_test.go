package reads

import (
	"encoding/json"
	"fmt"
	"testing"
)

// A task's summary reads on the task and on each sub-task row, absent when it has none; task.history keeps the line it was opened with
// and each change of it, so an earlier version stays readable.
func TestTaskSummaryReadsOnTheTaskItsSubTasksAndInItsHistory(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'story', 'amy', 'p1', 1), (2, 'a', 'bob', 'amy', 1), (3, 'b', 'bob', 'amy', 1)")
	run(t, e, "UPDATE tasks SET parent_task = 1 WHERE id IN (2, 3)")
	run(t, e, "UPDATE tasks SET summary = '탭이 한 줄로 보입니다' WHERE id = 2")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(10, 'amy', 'task_new', '{"task_id": 2, "request_id": 5, "owner": "bob", "expects": "report", "summary": "탭이 보입니다"}'),
		(11, 'amy', 'edit_task', '{"task_id": 2, "summary": {"old": "탭이 보입니다", "new": ""}}'),
		(12, 'bob', 'edit_task', '{"task_id": 2, "summary": {"old": "", "new": "탭이 한 줄로 보입니다"}}')`)
	if g := taskDetail(t, e, 1); g["summary"] != nil {
		t.Fatalf("a task without one has no summary: %v", g["summary"])
	}
	if g := taskDetail(t, e, 2); g["summary"] != "탭이 한 줄로 보입니다" {
		t.Fatalf("%v", g["summary"])
	}
	subs := taskDetail(t, e, 1)["subtasks"].([]any)
	if s, ok := subs[0].(map[string]any)["summary"]; s != "탭이 한 줄로 보입니다" || !ok {
		t.Fatalf("%v", subs[0])
	}
	if _, ok := subs[1].(map[string]any)["summary"]; ok {
		t.Fatalf("a sub-task without one has no summary: %v", subs[1])
	}
	got, err := e.taskHistory(nil, map[string]any{"task": json.Number("2")})
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, r := range got.(map[string]any)["rows"].([]any) {
		if m := r.(map[string]any); m["field"] == "summary" {
			lines = append(lines, fmt.Sprintf("%v %v: %q -> %q", m["by"], m["at"], m["was"], m["now"]))
		}
	}
	want := []string{
		`bob 1970-01-01T00:00:12Z: "" -> "탭이 한 줄로 보입니다"`,
		`amy 1970-01-01T00:00:11Z: "탭이 보입니다" -> ""`,
		`amy 1970-01-01T00:00:10Z: "" -> "탭이 보입니다"`,
	}
	if fmt.Sprint(lines) != fmt.Sprint(want) {
		t.Fatalf("got %q\nwant %q", lines, want)
	}
}
