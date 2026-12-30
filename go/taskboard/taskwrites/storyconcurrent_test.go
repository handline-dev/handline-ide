package taskwrites

import (
	"context"
	"testing"
)

func TestTwoChildrenFinishingTogetherReleaseTheStoryOnce(t *testing.T) {
	sdb, _, _ := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, own_part, queued_by) VALUES(1, 'story', 'boss', 'p1', 1, 1, 'done', 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task, request, queued_by) VALUES(2, 'first', 'w', 'boss', 1, 1, 1, 'boss'), (3, 'second', 'mgr', 'boss', 1, 1, 1, 'boss')",
		"INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(1, 2, 1), (1, 3, 1)")
	sdb.SetMaxOpenConns(1) // the daemon serializes the two writes
	home, _ := homes.Load(sdb)
	start := make(chan struct{})
	type finished struct {
		freed []string
		err   error
	}
	results := make(chan finished, 2)
	for _, id := range []int64{2, 3} {
		go func() {
			<-start
			tx, err := sdb.BeginTx(context.Background(), nil)
			if err != nil {
				results <- finished{err: err}
				return
			}
			defer func() { _ = tx.Rollback() }()
			var owner string
			if err := tx.QueryRowContext(context.Background(), "SELECT owner FROM tasks WHERE id=?", id).Scan(&owner); err != nil {
				results <- finished{err: err}
				return
			}
			done, err := MarkDone(tx, home.(string), owner, DoneIn{Task: id, Words: "finished"})
			if err == nil {
				err = tx.Commit()
			}
			if err != nil {
				results <- finished{err: err}
				return
			}
			results <- finished{freed: done.StoryFreed}
		}()
	}
	close(start)
	var freed int
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		freed += len(result.freed)
	}
	if freed != 1 {
		t.Fatalf("story owner was released %d times", freed)
	}
	storyRows(t, sdb, "SELECT COUNT(*) FROM task_blocks WHERE task_id=1", 0)
}
