package taskwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

func draftCall(id int, method, params, rid string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s"request_id":%q}}`, id, method, params, rid)
}

func errCode(r map[string]any) any {
	e, _ := r["error"].(map[string]any)
	if e == nil {
		return nil
	}
	return e["data"].(map[string]any)["code"]
}

func TestADraftKeepsItsBriefAndAsksNobody(t *testing.T) {
	d, mk := discardEnv(t)
	f := &fakeTeller{}
	r := call(t, mk("manager", f),
		draftCall(2, "task.new", `"owner":"worker","title":"later","body":"the brief","draft":true,`, "a1"),
		draftCall(3, "task.new", `"owner":"human","title":"x","draft":true,`, "a2"),
		draftCall(4, "task.new", `"owner":"worker","title":"y","draft":"yes",`, "a3"))
	if r[0]["error"] != nil || errCode(r[1]) != "refused" || errCode(r[2]) != "bad_request" {
		t.Fatalf("%v", r)
	}
	tid := int64(r[0]["result"].(map[string]any)["task"].(float64))
	task, err := db.GetTask(d, tid)
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := db.TaskState(d, task); st != "draft" {
		t.Fatalf("state %q", st)
	}
	for q, want := range map[sqltext.SQL]int{
		"SELECT COUNT(*) FROM requests WHERE state = 'queued'":                                         0, // the owner is not asked
		"SELECT COUNT(*) FROM agent_state WHERE current_task IS NOT NULL":                              0,
		"SELECT COUNT(*) FROM events WHERE kind = 'task_new' AND json_extract(payload, '$.draft') = 1": 1, // a story's sub-task (db.OpenedAsDraft)
	} {
		if got := count(t, d, q); got != want {
			t.Errorf("%s: %d, want %d", q, got, want)
		}
	}
	if got := count(t, d, "SELECT COUNT(*) FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = ? AND r.body = 'the brief' AND r.state = 'withdrawn'", tid); got != 1 {
		t.Errorf("withdrawn brief requests: %d, want 1", got)
	}
	if got := count(t, d, "SELECT COUNT(*) FROM tasks WHERE id = ? AND queued_by IS NULL", tid); got != 1 {
		t.Errorf("unqueued draft: %d, want 1", got)
	}
	// Queuing it runs it: it is no longer a draft.
	r = call(t, mk("manager", f), draftCall(2, "task.queue", fmt.Sprintf(`"tasks":[%d],`, tid), "b1"))
	if r[0]["error"] != nil {
		t.Fatalf("%v", r[0])
	}
	task, _ = db.GetTask(d, tid)
	if st, _ := db.TaskState(d, task); st == "draft" {
		t.Fatal("still a draft after task.queue")
	}
	// A founder's draft is a draft too.
	r = call(t, mk("", f), draftCall(2, "task.new", `"owner":"worker","title":"the founder's","draft":true,`, "c1"))
	tid = int64(r[0]["result"].(map[string]any)["task"].(float64))
	if task, _ = db.GetTask(d, tid); task.QueuedBy.Valid {
		t.Fatal("the founder's draft was queued")
	}
}
