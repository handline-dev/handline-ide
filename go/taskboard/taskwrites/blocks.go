package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// blockerRefusal is why blocksOn cannot be waited on, or "".
func blockerRefusal(tx *sql.Tx, blocksOn int64) (string, error) {
	t, err := getTask(tx, blocksOn)
	switch {
	case err != nil:
		return "", err
	case t == nil:
		return fmt.Sprintf("no task T%d", blocksOn), nil
	case t.ended():
		return fmt.Sprintf("task T%d is %s", blocksOn, t.endWord()), nil
	}
	return "", nil
}

func (t *task) ended() bool { return t.done() || t.DiscardedBy.Valid && t.DiscardedBy.String != "" }

// endWord is how an ended task is said to have ended: discarded wins over done.
func (t *task) endWord() string {
	if t.DiscardedBy.Valid && t.DiscardedBy.String != "" {
		return "discarded"
	}
	return "done"
}

// cyclePath is the waits from blocksOn back to tid that tid waiting on blocksOn would close into a loop, nil when it would not.
func cyclePath(tx *sql.Tx, tid, blocksOn int64) ([]int64, error) {
	type edge struct{ from, node int64 }
	seen := map[edge]bool{}
	var walk func(from, node int64) ([]int64, error)
	walk = func(from, node int64) ([]int64, error) {
		key := edge{from, node}
		if seen[key] {
			return nil, nil
		}
		seen[key] = true
		nexts, err := cycleNexts(tx, from, node)
		if err != nil {
			return nil, err
		}
		for _, n := range nexts {
			if n == tid {
				return []int64{node}, nil
			}
		}
		for _, n := range nexts {
			found, err := walk(node, n)
			if err != nil || found != nil {
				return append([]int64{node}, found...), err
			}
		}
		return nil, nil
	}
	return walk(tid, blocksOn)
}

// An outside request waits for a story as a whole, including open children; work of that story waits for its own part.
func cycleNexts(tx *sql.Tx, from, node int64) ([]int64, error) {
	next, err := db.BlocksOnIDs(tx, node)
	if err != nil {
		return nil, err
	}
	whole, err := (db.Story{Q: tx}).WholeWait(from, node)
	if errors.Is(err, sql.ErrNoRows) {
		return next, nil
	}
	if err != nil {
		return nil, err
	}
	if whole {
		children, err := (db.Story{Q: tx}).Descendants(node)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if !child.Ended() {
				next = append(next, child.ID)
			}
		}
	}
	return next, nil
}

// recordBlock records that tid cannot be worked until blocksOn is done. It answers the refusal, "" when the wait was recorded.
func recordBlock(tx *sql.Tx, tid, blocksOn int64, by string) (string, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return "", err
	}
	if t == nil {
		return fmt.Sprintf("no task T%d", tid), nil
	}
	if on, err := getTask(tx, blocksOn); err != nil {
		return "", err
	} else if on == nil {
		return fmt.Sprintf("no task T%d", blocksOn), nil
	}
	if t.ended() {
		return fmt.Sprintf("task T%d is %s", tid, t.endWord()), nil
	}
	if gone, err := blockerRefusal(tx, blocksOn); err != nil || gone != "" {
		return gone, err
	}
	if blocksOn == tid {
		return fmt.Sprintf("task T%d cannot block itself", tid), nil
	}
	ownDone, err := (db.Story{Q: tx}).FinishedPartWait(tid, blocksOn)
	if err != nil {
		return "", err
	}
	if ownDone {
		return fmt.Sprintf("task T%d's own part is done: work for that request cannot wait on it", blocksOn), nil
	}
	loop, err := cyclePath(tx, tid, blocksOn)
	if err != nil {
		return "", err
	}
	if loop != nil {
		ring := []string{fmt.Sprintf("T%d", tid)}
		for _, n := range loop {
			ring = append(ring, fmt.Sprintf("T%d", n))
		}
		ring = append(ring, fmt.Sprintf("T%d", tid))
		return fmt.Sprintf("task T%d cannot wait on T%d: that would be a cycle, %s", tid, blocksOn, strings.Join(ring, " -> ")), nil
	}
	if err := db.AddBlock(tx, tid, blocksOn); err != nil {
		return "", err
	}
	return "", addEvent(tx, by, "block_task", kv{"task_id", tid}, kv{"blocks_on", blocksOn})
}

// freeHolder lets go of tid when it is its owner's current task and now blocked. It answers that owner, "" for none.
func freeHolder(tx *sql.Tx, tid int64) (string, error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil || actor.IsPerson(t.Acting) || t.Acting == db.Gate {
		return "", err
	}
	if cur, ok, err := db.CurrentTask(tx, t.Acting); err != nil || !ok || cur != tid {
		return "", err
	}
	if bs, err := taskBlockers(tx, tid); err != nil || len(bs) == 0 {
		return "", err
	}
	return t.Acting, db.SetCurrentTask(tx, t.Acting, 0, false)
}

// freeHolders lets go of each of tids that is its owner's current task and now blocked (freeHolder), and answers those owners.
func freeHolders(tx *sql.Tx, tids ...int64) ([]string, error) {
	var freed []string
	for _, tid := range tids {
		o, err := freeHolder(tx, tid)
		if err != nil {
			return nil, err
		}
		if o != "" {
			freed = append(freed, o)
		}
	}
	return freed, nil
}

// freeStoryHolders releases any enclosing finished story that now waits for work.
func freeStoryHolders(tx *sql.Tx, parent int64) ([]string, error) {
	var freed []string
	seen := map[int64]bool{}
	for parent != 0 && !seen[parent] {
		seen[parent] = true
		next, part, err := (db.Story{Q: tx}).ParentPart(parent)
		if err != nil {
			return nil, err
		}
		if part.String == "done" {
			if holder, err := freeHolder(tx, parent); err != nil {
				return nil, err
			} else if holder != "" {
				freed = append(freed, holder)
			}
		}
		parent = next.Int64
	}
	return freed, nil
}

// unblock removes one waiting edge. It answers the refusal, "" when it was.
func unblock(tx *sql.Tx, tid, blocksOn int64, by string) (string, error) {
	t, err := getTask(tx, tid)
	if err != nil {
		return "", err
	}
	if t == nil {
		return fmt.Sprintf("no task T%d", tid), nil
	}
	gone, err := db.RemoveBlock(tx, tid, blocksOn)
	if err != nil {
		return "", err
	}
	if !gone {
		return fmt.Sprintf("task T%d is not waiting on T%d", tid, blocksOn), nil
	}
	newest, err := newestRequest(tx)
	if err != nil {
		return "", err
	}
	return "", addEvent(tx, by, "unblock_task", kv{"task_id", tid}, kv{"blocks_on", blocksOn}, kv{"after_request", newest})
}
