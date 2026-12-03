package reads

import (
	"fmt"
	"testing"
	"time"
)

// A day's report counts the tasks finished in it, every call made in it, and the task whose own calls cost the most; another day's are
// left out, and a day not YYYY-MM-DD is bad_request.
func TestADaysReportIsItsFinishedTasksSpendAndCostliestTask(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	day := time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local)
	at, before := day.Add(10*time.Hour).Unix(), day.Add(-time.Hour).Unix()
	run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at, done_evidence) VALUES"+
		"(1, 'lint rules', 'bob', 'p1', 1, NULL, NULL), (2, 'tab drags', 'bob', 'p1', 1, %d, 'x'), (3, 'yesterday', 'bob', 'p1', 1, %d, 'x')", at, before))
	run(t, e, fmt.Sprintf("INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, task_id) VALUES"+
		"('g', 's', 'r1', %d, 'claude-haiku-5-5', '/w', 4000000, 0, 0, 0, 0, 'bob', 1), ('g', 's', 'r2', %d, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', 2), "+
		"('g', 's', 'r3', %d, 'claude-haiku-5-5', '/w', 9000000, 0, 0, 0, 0, 'bob', 3), ('g', 's', 'r4', %d, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', NULL)",
		at, at+1, before, at+2))
	got, err := e.reportDay(nil, map[string]any{"day": "2026-12-03"})
	if err != nil {
		t.Fatal(err)
	}
	r := got.(map[string]any)
	c, _ := r["costliest"].(map[string]any)
	if r["day"] != "2026-12-03" || r["finished"] != int64(1) || r["usd"] != 6.0 || c["task"] != int64(1) || c["title"] != "lint rules" || c["usd"] != 4.0 {
		t.Fatalf("%v", r)
	}
	if w := r["waits"].(map[string]any); w["total"] != 0 || w["approve"] != 0 {
		t.Fatalf("waits %v", w)
	}
	if _, err := e.reportDay(nil, map[string]any{"day": "3 Dec"}); err == nil {
		t.Fatal("a day not YYYY-MM-DD")
	}
	if got, _ := dayStart(nil, day.Add(15*time.Hour)); !got.Equal(day) {
		t.Fatalf("today: %v", got)
	}
}
