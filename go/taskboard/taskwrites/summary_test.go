package taskwrites

import (
	"fmt"
	"strings"
	"testing"
)

// task.new sets a task's summary and task.edit changes or clears it, each change an edit_task event with the line it replaced; a line
// break is refused, and a summary-only edit tells nobody.
func TestSummaryIsSetOnNewChangedAndClearedByEditOneLineOnly(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	line := func(id int, method, params, rid string) string {
		return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s"request_id":%q}}`, id, method, params, rid)
	}
	code := func(r map[string]any) any { return r["error"].(map[string]any)["data"].(map[string]any)["code"] }
	tell := &fakeTeller{}
	r := call(t, mk("manager", tell),
		line(2, "task.new", `"owner":"worker","title":"t","summary":" 탭이 보입니다 ",`, "n1"),
		line(3, "task.new", `"owner":"worker","title":"u","summary":"one\ntwo",`, "n2"),
		line(4, "task.edit", `"task":1,"summary":"탭이 한 줄로 보입니다",`, "e1"),
		line(5, "task.edit", `"task":1,"summary":"탭이 한 줄로 보입니다",`, "e2"),
		line(6, "task.edit", `"task":1,"summary":"a\u2028b",`, "e3"),
		line(7, "task.edit", `"task":1,"summary":7,`, "e4"),
		line(8, "task.edit", `"task":1,"summary":"",`, "e5"),
		line(9, "task.edit", `"task":1,"title":"t2","summary":"",`, "e6"))
	if r[0]["result"] == nil || code(r[1]) != "bad_request" {
		t.Fatalf("set, a line break: %v", r[:2])
	}
	if got := r[2]["result"].(map[string]any)["said"]; got != "task T1 edited by manager: summary '탭이 보입니다' -> '탭이 한 줄로 보입니다'" {
		t.Fatalf("%v", got)
	}
	if code(r[3]) != "refused" || code(r[4]) != "bad_request" || code(r[5]) != "bad_request" || r[6]["result"] == nil || r[7]["result"] == nil {
		t.Fatalf("unchanged, a line break, not text, cleared, unchanged beside a title: %v", r[3:])
	}
	wantCounts(t, db, map[string]int{
		"SELECT COUNT(*) FROM tasks":                       1,
		"SELECT COUNT(*) FROM tasks WHERE summary IS NULL": 1,
		`SELECT COUNT(*) FROM events WHERE kind = 'task_new' AND payload LIKE '%"summary": "탭이 보입니다"%'`:                                             1,
		`SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND payload = '{"task_id": 1, "summary": {"old": "탭이 보입니다", "new": "탭이 한 줄로 보입니다"}}'`: 1,
		`SELECT COUNT(*) FROM events WHERE kind = 'edit_task' AND payload = '{"task_id": 1, "summary": {"old": "탭이 한 줄로 보입니다", "new": ""}}'`:        1,
		"SELECT COUNT(*) FROM events WHERE kind = 'edit_task'":                    3,
		"SELECT COUNT(*) FROM tasks WHERE title = 't2' AND edited_by = 'manager'": 1,
	})
	for _, n := range append(tell.notified, tell.told...) {
		if strings.Contains(n.Text, "summary") {
			t.Fatalf("a summary edit tells nobody: %v", n)
		}
	}
}
