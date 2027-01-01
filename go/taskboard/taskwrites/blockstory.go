package taskwrites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/jsontext"
)

func (e *editRun) addBlockers(tx *sql.Tx) error {
	for _, blocker := range e.blockers {
		before, err := db.TaskRequest(tx, blocker)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		why, err := recordBlock(tx, e.tid, blocker, e.me)
		if err != nil {
			return err
		}
		if why != "" {
			return refusal(why)
		}
		delivery, err := db.HoldBlockedOriginal(tx, e.tid)
		if err != nil {
			return err
		}
		if delivery != nil {
			e.done.Stopped = append(e.done.Stopped, Retired{RID: delivery.ID, Target: delivery.Target, Held: true})
		}
		said := fmt.Sprintf("task T%d now waits on T%d", e.tid, blocker)
		took, err := e.takeBackReady(tx, blocker)
		if err != nil {
			return err
		}
		if took {
			said += ", and its Ready for the owner is taken back"
		}
		freedStory, err := placeInheritedBlocker(tx, blocker, before, e.me)
		if err != nil {
			return err
		}
		e.done.Freed = append(e.done.Freed, freedStory...)
		freed, err := freeHolders(tx, e.tid) // after the take-back, which gives the task back to an agent
		if err != nil {
			return err
		}
		e.done.Freed = append(e.done.Freed, freed...)
		if err := e.waitNote(tx, said, blocker); err != nil {
			return err
		}
	}
	return nil
}

// placeInheritedBlocker places newly inherited work under its request, without refusing the already accepted wait when placement cycles.
func placeInheritedBlocker(tx *sql.Tx, blocker int64, before sql.NullInt64, by string) ([]string, error) {
	if before.Valid {
		return nil, nil
	}
	t, err := getTask(tx, blocker)
	if err != nil || t == nil || t.Parent.Valid || t.Owner == db.Gate {
		return nil, err
	}
	check, err := (db.Story{Q: tx}).CheckAgent(t.Owner)
	if err != nil || check {
		return nil, err
	}
	story, err := storyRequest(tx, blocker)
	if err != nil || story == 0 {
		return nil, err
	}
	if _, err := tx.ExecContext(context.Background(), "SAVEPOINT inherited_blocker"); err != nil {
		return nil, err
	}
	_, why, err := parentFor(tx, blocker, story)
	if err != nil {
		return nil, err
	}
	if why == "" {
		if err := (db.Story{Q: tx}).SetParent(blocker, story); err != nil {
			return nil, err
		}
		if _, err := moveStoryRequest(tx, blocker, story, 0, by); err != nil {
			return nil, err
		}
		why, err = checkMovedStoryWaits(tx, blocker, story, 0, by)
		if err != nil {
			return nil, err
		}
	}
	if why != "" {
		if _, err := tx.ExecContext(context.Background(), "ROLLBACK TO inherited_blocker"); err != nil {
			return nil, err
		}
		_, err := tx.ExecContext(context.Background(), "RELEASE inherited_blocker")
		return nil, err
	}
	freed, err := db.SyncStoryAncestors(tx, story, by)
	if err != nil {
		return nil, err
	}
	holders, err := freeStoryHolders(tx, story)
	if err != nil {
		return nil, err
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", blocker}, kv{"parent", jsontext.Pairs{{K: "old", V: ""}, {K: "new", V: fmt.Sprintf("T%d", story)}}}); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(context.Background(), "RELEASE inherited_blocker")
	return append(freed, holders...), err
}
