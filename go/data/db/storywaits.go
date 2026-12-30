package db

import (
	"database/sql"
	"errors"
	"fmt"
)

// StoryDiscarded reports whether parent or an ancestor is a discarded request story.
func StoryDiscarded(q Q, parent int64) (bool, error) {
	var discarded bool
	if err := q.QueryRow("WITH RECURSIVE ancestors(id, parent_task, own_part, discarded_by) AS (SELECT id, parent_task, own_part, discarded_by FROM tasks WHERE id=? UNION SELECT t.id, t.parent_task, t.own_part, t.discarded_by FROM tasks t JOIN ancestors a ON t.id=a.parent_task) SELECT EXISTS(SELECT 1 FROM ancestors WHERE own_part IS NOT NULL AND discarded_by IS NOT NULL)", parent).Scan(&discarded); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return discarded, nil
}

// Descendants lists all work below a task, including drafts and ended work.
func (s Story) Descendants(story int64) ([]*Task, error) {
	return storyDescendants(s.Q, story)
}

// GivenWork lists the first open given task on each branch.
func (s Story) GivenWork(story int64) ([]int64, error) {
	children, err := storyDescendants(s.Q, story)
	if err != nil {
		return nil, err
	}
	return storyGivenWork(s.Q, story, children)
}

func storyDescendants(q Q, story int64) ([]*Task, error) {
	return taskRows(q, "WITH RECURSIVE below(id) AS (SELECT id FROM tasks WHERE parent_task=? UNION SELECT t.id FROM tasks t JOIN below b ON t.parent_task=b.id) SELECT "+taskCols+" FROM tasks WHERE id IN (SELECT id FROM below) ORDER BY id", story)
}

// storyGivenWork is the first open given task on each branch below the story.
func storyGivenWork(q Q, story int64, children []*Task) ([]int64, error) {
	byParent := map[int64][]*Task{}
	for _, child := range children {
		byParent[child.ParentTask.Int64] = append(byParent[child.ParentTask.Int64], child)
	}
	var given []int64
	var walk func(int64) error
	walk = func(parent int64) error {
		for _, child := range byParent[parent] {
			state, err := TaskState(q, child)
			if err != nil {
				return err
			}
			if state == "queued" || state == "doing" {
				given = append(given, child.ID)
			} else if err := walk(child.ID); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(story); err != nil {
		return nil, err
	}
	return given, nil
}

// SyncStoryAncestors reconciles each enclosing story, nearest first, and returns owners whose final wait cleared.
func SyncStoryAncestors(q Q, parent int64, by string) ([]string, error) {
	seen := map[int64]bool{}
	var freed []string
	for parent != 0 && !seen[parent] {
		seen[parent] = true
		var next sql.NullInt64
		var part sql.NullString
		if err := q.QueryRow("SELECT parent_task, own_part FROM tasks WHERE id=?", parent).Scan(&next, &part); err != nil {
			return nil, err
		}
		if part.String == "done" {
			acting, err := syncOneStory(q, parent, by)
			if err != nil {
				return nil, err
			}
			if acting != "" {
				freed = append(freed, acting)
			}
		}
		parent = next.Int64
	}
	return freed, nil
}

func syncOneStory(q Q, story int64, by string) (string, error) {
	before, err := TaskWaits(q, story)
	if err != nil {
		return "", err
	}
	if !before {
		if err := q.QueryRow("WITH RECURSIVE below(id) AS (SELECT id FROM tasks WHERE parent_task=?1 UNION SELECT t.id FROM tasks t JOIN below b ON t.parent_task=b.id) SELECT EXISTS(SELECT 1 FROM task_blocks WHERE task_id=?1 AND blocks_on IN (SELECT id FROM below))", story).Scan(&before); err != nil {
			return "", err
		}
	}
	if err := syncStoryWaits(q, story, by); err != nil {
		return "", err
	}
	after, err := TaskWaits(q, story)
	if err != nil || !before || after {
		return "", err
	}
	return Acting(q, story)
}

// syncStoryWaits reconciles a finished story's waits with its given work in the caller's transaction.
func syncStoryWaits(q Q, story int64, by string) error {
	var part, evidence, discarded sql.NullString
	if err := q.QueryRow("SELECT own_part, done_evidence, discarded_by FROM tasks WHERE id = ?", story).Scan(&part, &evidence, &discarded); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return err
	}
	if part.String != "done" {
		return nil
	}
	children, err := storyDescendants(q, story)
	if err != nil {
		return err
	}
	given, err := storyGivenWork(q, story, children)
	if err != nil {
		return err
	}
	if len(given) != 0 && discarded.Valid {
		return fmt.Errorf("task T%d is discarded: it cannot take new work", story)
	}
	frontier := map[int64]bool{}
	for _, tid := range given {
		frontier[tid] = true
	}
	for _, child := range children {
		if frontier[child.ID] {
			if _, err := q.Exec("INSERT OR IGNORE INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, ?)", story, child.ID, Now()); err != nil {
				return err
			}
		} else {
			if _, err := q.Exec("DELETE FROM task_blocks WHERE task_id = ? AND blocks_on = ?", story, child.ID); err != nil {
				return err
			}
		}
	}
	if len(given) == 0 {
		return nil
	}
	if !evidence.Valid {
		return nil
	}
	if _, err := q.Exec("UPDATE tasks SET done_evidence = NULL, done_at = NULL, timeout_at = NULL, timeout_left = NULL, queued_by = COALESCE(queued_by, NULLIF(?, ''), owner), queued_at = COALESCE(queued_at, ?) WHERE id = ?", by, Now(), story); err != nil {
		return err
	}
	if err := RefreshSent(q, story); err != nil {
		return err
	}
	if err := SetTaskTodo(q, story, nil); err != nil {
		return err
	}
	after, err := NewestRequest(q)
	if err != nil {
		return err
	}
	_, err = AddEvent(q, by, "reopen_task", KV{"task_id", story}, KV{"own_part_kept", true}, KV{"after_request", after})
	return err
}
