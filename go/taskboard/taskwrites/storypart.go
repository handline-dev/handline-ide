package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/taskboard/taskresult"
)

func syncHandoverStory(tx *sql.Tx, h *Handover) error {
	parent, _, err := (db.Story{Q: tx}).ParentPart(h.Task)
	if err != nil {
		return err
	}
	if !parent.Valid {
		return nil
	}
	freed, err := syncQueuedStory(tx, parent.Int64, h.By)
	if err != nil {
		return err
	}
	h.Freed = append(h.Freed, freed...)
	return nil
}

// storyPartAndChildren includes only given children for a new story; legacy parents retain every open child.
func storyPartAndChildren(tx *sql.Tx, tid int64) (sql.NullString, []int64, error) {
	part, err := (db.Story{Q: tx}).Part(tid)
	if err != nil {
		return part, nil, err
	}
	if part.Valid {
		given, err := (db.Story{Q: tx}).GivenWork(tid)
		return part, given, err
	}
	kids, err := db.OpenChildTasks(tx, tid)
	if err != nil {
		return part, nil, err
	}
	var given []int64
	for _, child := range kids {
		given = append(given, child.ID)
	}
	return part, given, nil
}

func unblockStoryWork(tx *sql.Tx, tid int64, by string) ([]string, error) {
	waiters, err := (db.Story{Q: tx}).SameRequestWaiters(tid)
	if err != nil {
		return nil, err
	}
	var freed []string
	for _, waiter := range waiters {
		if _, err := unblock(tx, waiter, tid, by); err != nil {
			return nil, err
		}
		acting, err := db.Acting(tx, waiter)
		if err != nil {
			return nil, err
		}
		freed = append(freed, acting)
	}
	return freed, nil
}

// storyMaker is the most recent non-lander who handed the story to a lander, if its owner is a lander.
func storyMaker(tx *sql.Tx, t *task) (string, error) {
	if !goesToLandBy(tx, t.ID, t.Owner) {
		return "", nil
	}
	handoffs, err := (db.Story{Q: tx}).Handoffs(t.ID)
	if err != nil {
		return "", err
	}
	for _, handoff := range handoffs {
		if goesToLandBy(tx, t.ID, handoff[1]) && !goesToLandBy(tx, t.ID, handoff[0]) {
			return handoff[0], nil
		}
	}
	return "", nil
}

// finishStoryPart releases the maker and the same request's work, while the story waits for its given children.
func finishStoryPart(tx *sql.Tx, by string, t *task, in DoneIn, mark string, result taskresult.Result, finalize func() error) (*DoneResult, error) {
	tid := t.ID
	written, err := (db.Story{Q: tx}).FinishPart(tid)
	if err != nil {
		return nil, err
	}
	if !written {
		return nil, refusal(fmt.Sprintf("task T%d's own part was already finished", tid))
	}
	if _, err := db.AddComment(tx, tid, by, mark); err != nil {
		return nil, err
	}
	if !result.Empty() {
		if err := taskresult.Save(tx, tid, result); err != nil {
			return nil, err
		}
	}
	after, err := newestRequest(tx)
	if err != nil {
		return nil, err
	}
	payload := []kv{{"task_id", tid}, {"after_request", after}}
	for _, answer := range db.AnswersKV(in.Answers) {
		payload = append(payload, kv{answer.K, answer.V})
	}
	if err := addEvent(tx, by, "story_part_done", payload...); err != nil {
		return nil, err
	}
	if _, err := clearStack(tx, tid, by, ""); err != nil {
		return nil, err
	}
	if _, err := closeDeliveries(tx, tid); err != nil {
		return nil, err
	}
	if err := db.EndHeld(tx, tid, ""); err != nil {
		return nil, err
	}
	if err := db.RefreshSent(tx, tid); err != nil {
		return nil, err
	}
	if _, err := db.SetTaskQueued(tx, tid, by); err != nil {
		return nil, err
	}
	if err := clearProgress(tx, t.Acting, tid); err != nil {
		return nil, err
	}
	if current, held, err := db.CurrentTask(tx, t.Acting); err != nil {
		return nil, err
	} else if held && current == tid {
		const clearCurrent = false
		if err := db.SetCurrentTask(tx, t.Acting, 0, clearCurrent); err != nil {
			return nil, err
		}
	}
	if err := addEvent(tx, by, "release_task", kv{"task_id", tid}, kv{"reason", "own part done"}); err != nil {
		return nil, err
	}
	maker, err := storyMaker(tx, t)
	if err != nil {
		return nil, err
	}
	if maker != "" {
		if err := db.EditTask(tx, tid, by, db.TaskEdit{Owner: &maker}); err != nil {
			return nil, err
		}
	}
	freed, err := unblockStoryWork(tx, tid, by)
	if err != nil {
		return nil, err
	}
	freed = append(freed, t.Acting)
	moreFreed, err := db.SyncStoryAncestors(tx, tid, by)
	if err != nil {
		return nil, err
	}
	freed = append(freed, moreFreed...)
	outside, err := (db.Story{Q: tx}).OutsideWaiters(tid)
	if err != nil {
		return nil, err
	}
	said := fmt.Sprintf("task T%d's own part is done; it waits for its given work", tid)
	if len(outside) > 0 {
		said += "; other requests still wait for the whole: " + taskList(outside)
	}
	return &DoneResult{Said: strings.TrimSpace(said), Owner: t.Acting, StoryFreed: freed, Keep: finalize}, nil
}
