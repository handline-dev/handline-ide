package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
)

// storyRequest returns the new-style story served by a task, if any.
func storyRequest(tx *sql.Tx, tid int64) (int64, error) {
	return (db.Story{Q: tx}).ForTask(tid)
}

// moveStoryRequest updates a moved subtree without crossing independent request roots.
func moveStoryRequest(tx *sql.Tx, tid, parent, oldStory int64, by string) (string, error) {
	newStory, err := storyRequest(tx, parent)
	if err != nil {
		return "", err
	}
	if oldStory == 0 && newStory == 0 {
		return "", nil
	}
	var request sql.NullInt64
	if parent != 0 {
		request, err = db.TaskRequest(tx, parent)
		if err != nil {
			return "", err
		}
	}
	descendants, err := (db.Story{Q: tx}).Descendants(tid)
	if err != nil {
		return "", err
	}
	children := map[int64][]int64{}
	for _, child := range descendants {
		children[child.ParentTask.Int64] = append(children[child.ParentTask.Int64], child.ID)
	}
	changed, changedChildren := 0, 0
	var walk func(int64, bool) error
	const movedRoot, descendant = true, false
	walk = func(id int64, root bool) error {
		old, origin, from, openedBy, served, err := (db.Story{Q: tx}).Guess(id)
		if err != nil {
			return err
		}
		if old.Valid && old.Int64 == id {
			if !root || !origin.Valid || from.Valid || actor.IsPerson(openedBy) || served != 0 {
				return nil
			}
			if err := (db.Story{Q: tx}).ClearGuess(id); err != nil {
				return err
			}
		}
		if old != request {
			if err := (db.Story{Q: tx}).SetRequest(id, request, by); err != nil {
				return err
			}
			if err := addEvent(tx, by, "edit_task", kv{"task_id", id}, kv{"request", jsontext.Pairs{{K: "old", V: nullable(old)}, {K: "new", V: nullable(request)}}}); err != nil {
				return err
			}
			changed++
			if !root {
				changedChildren++
			}
		}
		for _, child := range children[id] {
			if err := walk(child, descendant); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(tid, movedRoot); err != nil {
		return "", err
	}
	if changed == 0 {
		return "", nil
	}
	return fmt.Sprintf("T%d and its %d sub-tasks now serve %s", tid, changedChildren, requestWords(request)), nil
}

// detachStoryWaits clears a finished ancestor's rows into the moving subtree.
func detachStoryWaits(tx *sql.Tx, parent, tid int64, by string) ([]string, error) {
	descendants, err := (db.Story{Q: tx}).Descendants(tid)
	if err != nil {
		return nil, err
	}
	ids := []int64{tid}
	for _, child := range descendants {
		ids = append(ids, child.ID)
	}
	var freed []string
	for parent != 0 {
		next, part, err := (db.Story{Q: tx}).ParentPart(parent)
		if err != nil {
			return nil, err
		}
		if part.String == "done" {
			acting, err := detachOneStory(tx, parent, ids, by)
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

func detachOneStory(tx *sql.Tx, story int64, ids []int64, by string) (string, error) {
	before, err := db.TaskWaits(tx, story)
	if err != nil {
		return "", err
	}
	for _, id := range ids {
		if _, err := unblock(tx, story, id, by); err != nil {
			return "", err
		}
	}
	after, err := db.TaskWaits(tx, story)
	if err != nil || !before || after {
		return "", err
	}
	return db.Acting(tx, story)
}

// checkMovedStoryWaits drops completed own-part waits and checks cycles after attribution changes.
func checkMovedStoryWaits(tx *sql.Tx, tid, parent, oldStory int64, by string) (string, error) {
	story, err := storyRequest(tx, parent)
	if err != nil {
		return "", err
	}
	if story == 0 && oldStory == 0 {
		return "", nil
	}
	var part sql.NullString
	if story != 0 {
		part, err = (db.Story{Q: tx}).Part(story)
		if err != nil {
			return "", err
		}
	}
	descendants, err := (db.Story{Q: tx}).Descendants(tid)
	if err != nil {
		return "", err
	}
	ids := []int64{tid}
	for _, child := range descendants {
		ids = append(ids, child.ID)
	}
	for _, id := range ids {
		if part.String == "done" {
			request, err := db.TaskRequest(tx, id)
			if err != nil {
				return "", err
			}
			if request.Valid && request.Int64 == story {
				if _, err := unblock(tx, id, story, by); err != nil {
					return "", err
				}
			}
		}
		blockers, err := db.BlocksOnIDs(tx, id)
		if err != nil {
			return "", err
		}
		for _, blocker := range blockers {
			loop, err := cyclePath(tx, id, blocker)
			if err != nil {
				return "", err
			}
			if loop != nil {
				return fmt.Sprintf("task T%d cannot move under T%d: its waits would form a cycle; use --request to place work without a parent wait", tid, parent), nil
			}
		}
	}
	if part.String == "done" {
		given, err := (db.Story{Q: tx}).GivenWork(story)
		if err != nil {
			return "", err
		}
		for _, id := range given {
			loop, err := cyclePath(tx, story, id)
			if err != nil {
				return "", err
			}
			if loop != nil {
				return fmt.Sprintf("task T%d cannot move under T%d: its waits would form a cycle", tid, parent), nil
			}
		}
	}
	return "", nil
}
