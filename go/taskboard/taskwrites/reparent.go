package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
)

// reparented is a move setParent made: its message, the holders whose turn the move changes, and the old and new parent's owners.
type reparented struct {
	msg    string
	freed  []string
	owners []string
}

// setParent moves tid under parent (0: to the top): the old parent stops waiting on it, and an open new parent waits on it while it is
// open. It answers the refusal ("" when it moved) and the move.
func setParent(tx *sql.Tx, home string, tid, parent int64, by string) (why string, m reparented, err error) {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return fmt.Sprintf("no task T%d", tid), m, err
	}
	if why, err := moveRefusal(tx, home, t, parent, by); err != nil || why != "" {
		return why, m, err
	}
	if t.Parent.Int64 == parent {
		if parent == 0 && !actor.IsPerson(t.OpenedBy) {
			isRoot, err := db.AgentRequestRoot(tx, tid)
			if err != nil {
				return "", m, err
			}
			if isRoot {
				why, msg, err := setRequest(tx, home, tid, by, 0)
				m.msg = msg
				return why, m, err
			}
		}
		return fmt.Sprintf("task T%d already sits there - nothing to move", tid), m, nil
	}
	p, why, err := parentFor(tx, tid, parent)
	if err != nil || why != "" {
		return why, m, err
	}
	oldStory, err := storyRequest(tx, tid)
	if err != nil {
		return "", m, err
	}
	oldFreed, err := detachStoryWaits(tx, t.Parent.Int64, tid, by)
	if err != nil {
		return "", m, err
	}
	m.freed = append(m.freed, oldFreed...)
	if t.Parent.Valid {
		if old, err := getTask(tx, t.Parent.Int64); err != nil {
			return "", m, err
		} else if old != nil {
			m.owners = append(m.owners, old.Owner)
			if why, err := unblock(tx, old.ID, tid, by); err != nil {
				return "", m, err
			} else if why == "" { // it waited on tid; with nothing else to wait on, its holder may take it up again
				if left, err := taskBlockers(tx, old.ID); err != nil {
					return "", m, err
				} else if len(left) == 0 && old.Acting != "" {
					m.freed = append(m.freed, old.Acting)
				}
			}
		}
	}
	if p != nil {
		m.owners = append(m.owners, p.Owner)
	}
	gone, err := dropCovers(tx, tid, by, t.Parent.Int64)
	if err != nil {
		return "", m, err
	}
	newParent := sql.NullInt64{Int64: parent, Valid: parent != 0}
	if _, err := tx.Exec("UPDATE tasks SET parent_task = ? WHERE id = ?", newParent, tid); err != nil {
		return "", m, err
	}
	requestMessage, err := moveStoryRequest(tx, tid, parent, oldStory, by)
	if err != nil {
		return "", m, err
	}
	if why, err := checkMovedStoryWaits(tx, tid, parent, oldStory, by); err != nil || why != "" {
		return why, m, err
	}
	if p != nil && !p.done() && !t.ended() {
		why, holder, err := explicitParentWait(tx, parent, tid, by)
		if err != nil || why != "" {
			return why, m, err
		}
		if holder != "" {
			m.freed = append(m.freed, holder)
		}
	}
	for _, ancestor := range []int64{t.Parent.Int64, parent} {
		if ancestor != 0 {
			freed, err := db.SyncStoryAncestors(tx, ancestor, by)
			if err != nil {
				return "", m, err
			}
			m.freed = append(m.freed, freed...)
			blocked, err := freeStoryHolders(tx, ancestor)
			if err != nil {
				return "", m, err
			}
			m.freed = append(m.freed, blocked...)
		}
	}
	old, now := parentRef(t.Parent), parentRef(newParent)
	if err := addEvent(tx, by, "edit_task", kv{"task_id", tid}, kv{"parent", jsontext.Pairs{{K: "old", V: old}, {K: "new", V: now}}}); err != nil {
		return "", m, err
	}
	if m.msg = fmt.Sprintf("task T%d moved under %s", tid, now); now == "" {
		m.msg = fmt.Sprintf("task T%d moved from under %s to the top", tid, old)
	}
	if len(gone) > 0 {
		m.msg += fmt.Sprintf(", leaving its %s of %s", coversWords(gone), old)
	}
	if requestMessage != "" {
		m.msg += "; " + requestMessage
	}
	return "", m, nil
}

func explicitParentWait(tx *sql.Tx, parent, tid int64, by string) (string, string, error) {
	part, err := (db.Story{Q: tx}).Part(parent)
	if err != nil {
		return "", "", err
	}
	child, err := db.GetTask(tx, tid)
	if err != nil {
		return "", "", err
	}
	state, err := db.TaskState(tx, child)
	if err != nil || part.Valid && state == "draft" {
		return "", "", err
	}
	if why, err := recordBlock(tx, parent, tid, by); err != nil || why != "" {
		if err == nil && part.String == "open" {
			why += "; use --request to place work without a parent wait"
		}
		return why, "", err
	}
	holder, err := freeHolder(tx, parent)
	return "", holder, err
}

// moveRefusal is why by may not move t under parent, "" when it may: the task, its parent and the new one are each a person's to act on.
func moveRefusal(tx *sql.Tx, home string, t *task, parent int64, by string) (string, error) {
	moved := []int64{t.ID}
	for _, id := range []int64{parent, t.Parent.Int64} {
		if id == 0 {
			continue
		}
		if ok, err := hasTask(tx, id); err != nil || !ok {
			return fmt.Sprintf("no task T%d", id), err
		}
		moved = append(moved, id)
	}
	for _, id := range moved {
		if why, err := personRefusal(tx, home, id, by, "move tasks under or out of"); err != nil || why != "" {
			return why, err
		}
	}
	return "", nil
}

// parentFor is the task tid would go under (nil for the top), or why it cannot go there.
func parentFor(tx *sql.Tx, tid, parent int64) (*task, string, error) {
	if parent == 0 {
		return nil, "", nil
	}
	if parent == tid {
		return nil, fmt.Sprintf("task T%d cannot be its own parent", tid), nil
	}
	p, err := getTask(tx, parent)
	if err != nil || p == nil {
		return nil, fmt.Sprintf("no task T%d", parent), err
	}
	if p.DiscardedBy.Valid && p.DiscardedBy.String != "" {
		return nil, fmt.Sprintf("task T%d is discarded - a task cannot go under it", parent), nil
	}
	if discarded, err := db.StoryDiscarded(tx, parent); err != nil {
		return nil, "", err
	} else if discarded {
		return nil, fmt.Sprintf("task T%d is under a discarded story - a task cannot go under it", parent), nil
	}
	if under, err := isUnder(tx, parent, tid); err != nil || under {
		return nil, fmt.Sprintf("task T%d cannot go under T%d: T%d sits under it", tid, parent, parent), err
	}
	return p, "", nil
}

// parentRef is a parent as an edit records it: T<n>, "" for none.
func parentRef(p sql.NullInt64) string {
	if !p.Valid {
		return ""
	}
	return fmt.Sprintf("T%d", p.Int64)
}
