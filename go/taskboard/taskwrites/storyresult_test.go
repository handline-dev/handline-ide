package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/taskboard/taskresult"
)

func TestStoryKeepsItsLandedCommitWhenTheWholeFinishesWithPictures(t *testing.T) {
	home := t.TempDir()
	sdb, _, run := reportEnvIn(t, home,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'open', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'work', 'w', 'boss', 1, 1, 1, 'boss')")
	tx, err := sdb.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	story, err := getTask(tx, 1)
	if err != nil {
		t.Fatal(err)
	}
	commit := strings.Repeat("a", 40)
	if _, err := finishStoryPart(tx, story.Acting, story, DoneIn{}, "landed", taskresult.Result{Commit: commit, Branch: "main", Landed: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	storyOK(t, run, "w", "task.done", "finish-work", `,"task":2,"evidence":"finished"`)
	shot := pngFile(t, home, "result.png", 100)
	storyOK(t, run, "human", "task.done", "finish-whole", fmt.Sprintf(`,"task":1,"evidence":"whole result","shots":[%q]`, shot))
	result, err := taskresult.Get(sdb, 1)
	if err != nil || result.Commit != commit || result.Branch != "main" || !result.Landed || len(result.Shots) != 1 {
		t.Fatalf("whole result: %+v %v", result, err)
	}
}
