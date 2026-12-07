package supervisor

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// The story's holder, told its last sub-task closed, is told which of its done lines are open: covered, every cover done, none answered.
func TestTheStorysHolderIsToldItsOpenLinesWhenItsLastSubTaskCloses(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	story := r.newTask(r.k("bob"), r.k("alice"), "story")
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")); return err }())
	sub, _ := db.NewTask(r.DB, "part", r.k("alice"), r.k("bob"), story, db.DefaultPriority, "", 0, "")
	r.must(db.AddBlock(r.DB, story, sub))
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")); return err }())
	for _, text := range []string{"one", "two", "three"} {
		_, err := db.AddTaskLine(r.DB, story, text)
		r.must(err)
	}
	r.must(db.SetTaskCovers(r.DB, sub, story, []int64{1, 2, 3}))
	_, err := db.MarkTaskDone(r.DB, sub, "built it", "reason")
	r.must(err)
	_, err = db.AddEvent(r.DB, r.k("alice"), "mark_task_done", append([]db.KV{{K: "task_id", V: sub}},
		db.AnswersKV([]db.LineAnswer{{N: 2, Kind: db.AnswerTest, Name: "TestTwo", File: "a_test.go", Sha: "abc"}})...)...)
	r.must(err)
	r.term.typed = nil
	_, err = r.ReleaseEndedBlockers()
	r.must(err)
	typed := strings.Join(r.term.typed, "\n")
	if !strings.Contains(typed, "is unblocked") || !strings.Contains(typed, "'s done lines 1, 3 are open: every sub-task covering them is done and none answered them") {
		t.Fatalf("%q", r.term.typed)
	}
}
