package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// The agent that made a task Ready records the founder's OK from a comment of theirs written after the Ready: the same verdict as his
// button, keeping the agent and the comment, which the land check takes as his OK. Any other comment, caller or task is refused.
func TestTheAssigneeRecordsTheFoundersOKFromTheirComment(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.commit(1)
	comment := func(by, text string) int64 {
		t.Helper()
		if got := errText(e.as(by, "task.comment.add", fmt.Sprintf(`"task":1,"text":%q,`, text))); got != "" {
			t.Fatal(got)
		}
		return int64(count(t, e.d, "SELECT MAX(id) FROM task_comments"))
	}
	ok := func(by string, mid int64) string {
		t.Helper()
		return errText(e.as(by, "task.ok", fmt.Sprintf(`"task":1,"comment":%d,`, mid)))
	}

	early := comment("", "looks good")
	if got := ok(e.worker, early); !strings.Contains(got, "T1 is not Ready") {
		t.Fatalf("a task not Ready: %q", got)
	}
	if got := e.finish(1, true); !strings.HasPrefix(got, "T1 is Ready for the founder") {
		t.Fatal(got)
	}
	if got := ok(e.worker, early); !strings.Contains(got, "came before T1 was Ready") {
		t.Fatalf("a comment older than the Ready: %q", got)
	}
	mine := comment(e.worker, "the founder said OK in chat")
	if got := ok(e.worker, mine); !strings.Contains(got, "is not the founder's") {
		t.Fatalf("an agent's comment: %q", got)
	}
	exec(t, e.d, "INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'p2', 'ship it', 1)")
	if got := ok(e.worker, int64(count(t, e.d, "SELECT MAX(id) FROM task_comments"))); !strings.Contains(got, "is not the founder's") {
		t.Fatalf("another person's comment: %q", got)
	}
	yes := comment("", "좋아요, 올려주세요")
	if got := ok(e.lander, yes); !strings.Contains(got, "T1 is not yours") {
		t.Fatalf("another agent: %q", got)
	}
	if got := errText(e.as(e.worker, "task.ok", `"task":1,`)); !strings.Contains(got, "only from their comment") {
		t.Fatalf("an agent with no comment: %q", got)
	}
	if errCode(e.as("", "task.ok", fmt.Sprintf(`"task":1,"comment":%d,`, yes))) != "bad_request" {
		t.Fatal("the founder named a comment")
	}
	if r := e.review(1); !r.Ready || r.OK {
		t.Fatalf("a refused OK moved it: %+v", r)
	}

	if got := ok(e.worker, yes); got != "" {
		t.Fatal(got)
	}
	r := e.review(1)
	if r.Ready || !r.OK || r.Auto || r.OKFrom != yes || r.Judged != r.Content || e.holder(1) != e.lander {
		t.Fatalf("%+v, held by %s", r, e.holder(1))
	}
	if count(t, e.d, fmt.Sprintf("SELECT COUNT(*) FROM events WHERE kind = 'task_verdict' AND agent = %q AND "+
		"json_extract(payload, '$.by') = %q AND json_extract(payload, '$.evidence') = %d", actor.OwnerKey, e.worker, yes)) != 1 {
		t.Fatal("the verdict is not the founder's with the agent and the comment")
	}
	if count(t, e.d, fmt.Sprintf("SELECT COUNT(*) FROM requests WHERE target = %q AND body LIKE '%%OK, merge (the founder''s comment %d), at %%'",
		e.lander, yes)) != 1 {
		t.Fatal("the lander is not told whose OK it is")
	}
	if tid, err := db.OKFor(e.d, r.Content); err != nil || tid != 1 {
		t.Fatalf("the land check does not take it: %d %v", tid, err)
	}
}
