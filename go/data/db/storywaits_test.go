package db

import (
	"reflect"
	"testing"
)

func TestStoryWaitsOnlyOnRecordedEdges(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, own_part) VALUES(1, 'old', 'a1', 'p1', 1, NULL, NULL), (2, 'old child', 'a2', 'a1', 1, 1, NULL), (3, 'story', 'a1', 'p1', 1, NULL, 'open'), (4, 'story child', 'a2', 'a1', 1, 3, NULL)"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		task, child int64
		want        []int64
	}{
		{1, 2, []int64{2}},
		{3, 4, nil},
	} {
		got, err := TaskWaitsOn(q, test.task)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Fatalf("task %d waits on %v, want %v: %v", test.task, got, test.want, err)
		}
		waiters, err := WaitersOn(q, test.child)
		if err != nil || (len(waiters) > 0) != (len(test.want) > 0) {
			t.Fatalf("child %d waiters %v: %v", test.child, waiters, err)
		}
	}
	if _, err := q.Exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(3, 4, 1)"); err != nil {
		t.Fatal(err)
	}
	if got, err := TaskWaitsOn(q, 3); err != nil || !reflect.DeepEqual(got, []int64{4}) {
		t.Fatalf("explicit wait %v: %v", got, err)
	}
}

func TestNewRequestRootStartsItsOwnPart(t *testing.T) {
	q := open(t)
	root, err := NewTask(q, "request", "a1", "p1", 0, DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	child, err := NewTask(q, "work", "a2", "a1", root, DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	var part string
	if err := q.QueryRow("SELECT COALESCE(own_part, '') FROM tasks WHERE id=?", root).Scan(&part); err != nil || part != "open" {
		t.Fatalf("request own part %q: %v", part, err)
	}
	var childPart string
	if err := q.QueryRow("SELECT COALESCE(own_part, '') FROM tasks WHERE id=?", child).Scan(&childPart); err != nil || childPart != "" {
		t.Fatalf("child own part %q: %v", childPart, err)
	}
}

func TestQueueingWorkAndItsStoryWaitAreAtomic(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, own_part) VALUES(1, 'story', 'a1', 'p1', 1, 'done'); INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task) VALUES(2, 'work', 'a2', 'a1', 1, 1); CREATE TRIGGER refuse_story_wait BEFORE INSERT ON task_blocks BEGIN SELECT RAISE(ABORT, 'wait refused'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetTaskQueued(q, 2, "a1"); err == nil {
		t.Fatal("queue succeeded despite a failed story wait")
	}
	var queued bool
	if err := q.QueryRow("SELECT queued_by IS NOT NULL FROM tasks WHERE id=2").Scan(&queued); err != nil || queued {
		t.Fatalf("work queued after rollback: %v, %v", queued, err)
	}
}

func TestStoryPartAnswersSurviveReopenForNewWork(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'a1', 'story_part_done', '{"task_id":1,"answers":[{"n":1,"kind":"test","name":"check"}]}'), (2, 'a1', 'reopen_task', '{"task_id":1,"own_part_kept":true}')`); err != nil {
		t.Fatal(err)
	}
	answers, err := TaskAnswers(q, 1)
	if err != nil || len(answers) != 1 || answers[0].Name != "check" {
		t.Fatalf("answers after new work: %+v %v", answers, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts, agent, kind, payload) VALUES(3, 'a1', 'reopen_task', '{"task_id":1}')`); err != nil {
		t.Fatal(err)
	}
	answers, err = TaskAnswers(q, 1)
	if err != nil || len(answers) != 0 {
		t.Fatalf("answers after ordinary reopen: %+v %v", answers, err)
	}
}

func TestStoryWaitsTrackGivenChildrenAndReopen(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, own_part, queued_by, done_evidence, done_at) VALUES(1, 'story', 'a1', 'p1', 1, NULL, 'done', NULL, 'finished', 10), (2, 'given', 'a2', 'a1', 1, 1, NULL, 'a1', NULL, NULL), (3, 'draft', 'a2', 'a1', 1, 1, NULL, NULL, NULL, NULL)"); err != nil {
		t.Fatal(err)
	}
	if err := syncStoryWaits(q, 1, "a1"); err != nil {
		t.Fatal(err)
	}
	if got, err := TaskWaitsOn(q, 1); err != nil || !reflect.DeepEqual(got, []int64{2}) {
		t.Fatalf("given work: %v %v", got, err)
	}
	var done, kept bool
	if err := q.QueryRow("SELECT done_evidence IS NOT NULL, own_part='done' FROM tasks WHERE id=1").Scan(&done, &kept); err != nil || done || !kept {
		t.Fatalf("story reopened=%v part kept=%v: %v", !done, kept, err)
	}
	story, err := GetTask(q, 1)
	if err != nil {
		t.Fatal(err)
	}
	if state, err := TaskState(q, story); err != nil || state != "queued" {
		t.Fatalf("reopened story state %s: %v", state, err)
	}
	if _, err := q.Exec("UPDATE tasks SET queued_by=NULL WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	if err := syncStoryWaits(q, 1, "a1"); err != nil {
		t.Fatal(err)
	}
	if got, err := TaskWaitsOn(q, 1); err != nil || len(got) != 0 {
		t.Fatalf("parked work: %v %v", got, err)
	}
}

func TestStoryWaitsReachGivenWorkBelowEndedAndDraftTasks(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, own_part, queued_by, done_evidence) VALUES(1, 'story', 'a1', 'p1', 1, NULL, 'done', 'p1', 'finished'), (2, 'ended', 'a2', 'a1', 1, 1, NULL, 'a1', 'done'), (3, 'draft', 'a2', 'a1', 1, 2, NULL, NULL, NULL), (4, 'given', 'a2', 'a1', 1, 3, NULL, 'a1', NULL)"); err != nil {
		t.Fatal(err)
	}
	if err := syncStoryWaits(q, 1, "a1"); err != nil {
		t.Fatal(err)
	}
	if got, err := TaskWaitsOn(q, 1); err != nil || !reflect.DeepEqual(got, []int64{4}) {
		t.Fatalf("given grandchild: %v %v", got, err)
	}
	if _, err := q.Exec("UPDATE tasks SET done_evidence=NULL WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	if err := syncStoryWaits(q, 1, "a1"); err != nil {
		t.Fatal(err)
	}
	if got, err := TaskWaitsOn(q, 1); err != nil || !reflect.DeepEqual(got, []int64{2}) {
		t.Fatalf("nearest given ancestor: %v %v", got, err)
	}
}
