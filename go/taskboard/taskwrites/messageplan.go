package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
)

// messagePlan is resolved without writes; its promotion runs only after the task ask is accepted.
type messagePlan struct {
	message       *db.Request
	task, request int64
	promote       bool
}

func (n *newRun) inferMessageRequest(tx *sql.Tx, req sql.NullInt64) (sql.NullInt64, error) {
	check, err := (db.Story{Q: tx}).CheckAgent(n.owner)
	if err != nil {
		return req, err
	}
	if check {
		return req, nil
	}
	n.plan, err = resolveMessage(tx, n.me)
	if err != nil {
		return req, err
	}
	if n.plan == nil {
		n.parent, err = requestHeld(tx, n.me)
		if err != nil {
			return req, err
		}
		return n.inferredPlacement(tx, req)
	}
	if n.plan.request == 0 {
		return req, nil
	}
	req = sql.NullInt64{Int64: n.plan.request, Valid: true}
	if !n.plan.promote {
		part, err := (db.Story{Q: tx}).Part(n.plan.request)
		if err != nil {
			return req, err
		}
		if part.Valid {
			n.parent = n.plan.request
		}
	}
	return n.inferredPlacement(tx, req)
}

func (n *newRun) inferredPlacement(tx *sql.Tx, req sql.NullInt64) (sql.NullInt64, error) {
	n.hasParent = n.parent != 0
	if n.hasParent {
		part, err := (db.Story{Q: tx}).Part(n.parent)
		if err != nil {
			return req, err
		}
		n.placementOnly = part.Valid
	}
	return req, nil
}

func messageTask(tx *sql.Tx, rid int64) (int64, int64, bool, error) {
	tid, err := requestTask(tx, rid)
	if err != nil || tid == 0 {
		return 0, 0, false, err
	}
	fields, err := db.ReadMessageTask(tx, tid)
	if err != nil {
		return 0, 0, false, err
	}
	if fields.Discarded.Valid || !fields.Request.Valid {
		return 0, 0, false, nil
	}
	if discarded, err := db.StoryDiscarded(tx, tid); err != nil || discarded {
		return 0, 0, false, err
	}
	promote := fields.From.Valid && fields.From.Int64 == rid && !actor.IsPerson(fields.Opened) && !actor.IsPerson(fields.Reporter.String) && !fields.Parent.Valid && fields.Request.Int64 == tid
	return tid, fields.Request.Int64, promote, nil
}

func resolveMessage(tx *sql.Tx, agent string) (*messagePlan, error) {
	message, err := db.MessageOfTurn(tx, agent)
	if err != nil || message == nil {
		return nil, err
	}
	plan := &messagePlan{message: message}
	plan.task, plan.request, plan.promote, err = messageTask(tx, message.ID)
	if err != nil || plan.task != 0 {
		return plan, err
	}
	if !message.ParentID.Valid && !message.ChainID.Valid {
		return plan, nil
	}
	ids, err := db.MessageThread(tx, message)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		tid, request, _, err := messageTask(tx, id)
		if err != nil {
			return nil, err
		}
		if tid != 0 {
			plan.task, plan.request = tid, request
			return plan, nil
		}
	}
	return plan, nil
}

// promoteMessage moves a message's first task under a story while keeping its work and waits intact.
func promoteMessage(tx *sql.Tx, plan *messagePlan, by string, draft bool) (int64, error) {
	first := plan.task
	queued, ended, err := db.MessagePromotionState(tx, first)
	if err != nil {
		return 0, err
	}
	if err := db.ClearMessageOrigin(tx, first); err != nil {
		return 0, err
	}
	story, err := makeMessageStory(tx, plan.message.ID, plan.message, plan.message.Target, "", by)
	if err != nil {
		return 0, err
	}
	served, err := db.MessageServedTasks(tx, first)
	if err != nil {
		return 0, err
	}
	for _, id := range served {
		if err := db.MoveMessageRequest(tx, id, first, story); err != nil {
			return 0, err
		}
		if err := addEvent(tx, by, "edit_task", kv{"task_id", id}, kv{"request", jsontext.Pairs{{K: "old", V: first}, {K: "new", V: story}}}); err != nil {
			return 0, err
		}
	}
	if !ended.Valid {
		children, err := db.MessageDefaultChildren(tx, first)
		if err != nil {
			return 0, err
		}
		for _, child := range children {
			if _, err := dropCovers(tx, child, by, first); err != nil {
				return 0, err
			}
			if err := (db.Story{Q: tx}).SetParent(child, story); err != nil {
				return 0, err
			}
			if err := addEvent(tx, by, "edit_task", kv{"task_id", child}, kv{"parent", jsontext.Pairs{{K: "old", V: fmt.Sprintf("T%d", first)}, {K: "new", V: fmt.Sprintf("T%d", story)}}}); err != nil {
				return 0, err
			}
		}
	}
	if err := (db.Story{Q: tx}).SetParent(first, story); err != nil {
		return 0, err
	}
	if err := addEvent(tx, by, "edit_task", kv{"task_id", first}, kv{"parent", jsontext.Pairs{{K: "old", V: ""}, {K: "new", V: fmt.Sprintf("T%d", story)}}}); err != nil {
		return 0, err
	}
	if queued.Valid && !ended.Valid || !draft {
		if err := db.MarkMessageStoryDone(tx, story); err != nil {
			return 0, err
		}
		if _, err := db.SyncStoryAncestors(tx, story, by); err != nil {
			return 0, err
		}
	}
	return story, nil
}
