package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// The founder makes a Ready task a draft, begun or only sent: nobody holds it and it is Ready no more. An agent may not, and is told why.
func TestOnlyTheFounderMakesAReadyTaskADraft(t *testing.T) {
	for _, begun := range []bool{false, true} {
		t.Run(fmt.Sprintf("begun %v", begun), func(t *testing.T) {
			e := newScreenEnv(t)
			e.draft(2)
			e.edit("go/a.go", 0, 1, "daemon")
			e.commit(2)
			exec(t, e.d, "UPDATE tasks SET sent_at = 1 WHERE id = 2")
			if begun {
				if _, err := db.AddEvent(e.d, e.worker, "task_begin", db.KV{K: "task_id", V: 2}); err != nil {
					t.Fatal(err)
				}
			}
			if got := e.finish(2, noRecord); !strings.Contains(got, "is Ready for the founder") {
				t.Fatal(got)
			}
			draft := func(by string) string { return errText(e.as(by, "task.draft", `"tasks":[2],`)) }
			if got := draft(e.worker); !strings.Contains(got, "only they can make it a draft") || !e.review(2).Ready {
				t.Fatalf("an agent's draft: %q", got)
			}
			if got := draft(""); got != "" {
				t.Fatalf("the founder's draft: %q", got)
			}
			task, err := db.GetTask(e.d, 2)
			if err != nil {
				t.Fatal(err)
			}
			if st, err := db.TaskState(e.d, task); err != nil || st != "draft" || e.holder(2) != e.worker || e.review(2).Ready {
				t.Fatalf("state %s (%v), holder %q, %+v", st, err, e.holder(2), e.review(2))
			}
		})
	}
}
