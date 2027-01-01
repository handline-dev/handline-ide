package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/store"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

// What a task's end does in the tables: it ends the task, clears the blocks on it, tells those it unblocked and tells the
// parent's owner how the child ended. The says it writes are rows; typing them at their target is the Teller's, once the
// write has committed.

const noticeFrom = "sys"

// told is a say written for its target, to be delivered after the commit.
type told = db.Notice

// linked is a request linked to a task, as it is now.
type linked struct {
	ID                             int64
	Requester, Target, State, Kind string
	LandedAt, DeliveredAt          sql.NullInt64
	QueueOrder                     sql.NullFloat64
}

// asks is whether the request is work still being asked for: a say born landed never counts.
func (r linked) asks() bool {
	return r.State == "queued" || r.State == "landed" && r.Kind == "task" && r.QueueOrder.Valid
}

func taskRequests(tx *sql.Tx, tid int64) ([]linked, error) {
	rows, err := tx.Query("SELECT r.id, r.requester, r.target, r.state, COALESCE(r.kind, ''), r.landed_at, r.delivered_at, r.queue_order "+
		"FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? ORDER BY r.id", tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []linked
	for rows.Next() {
		var r linked
		if err := rows.Scan(&r.ID, &r.Requester, &r.Target, &r.State, &r.Kind, &r.LandedAt, &r.DeliveredAt, &r.QueueOrder); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

const openSQL = "done_evidence IS NULL AND discarded_by IS NULL"

func openChildren(tx *sql.Tx, tid int64) ([]int64, error) {
	return db.IDs(tx, "SELECT id FROM tasks WHERE parent_task = ? AND "+openSQL+" ORDER BY priority, id", tid)
}

// blockers are the unfinished or discarded tasks still blocking tid.
type blocker struct {
	ID        int64
	Parent    sql.NullInt64
	Discarded bool
}

func taskBlockers(tx *sql.Tx, tid int64) ([]blocker, error) {
	rows, err := tx.QueryContext(context.Background(), string("SELECT t.id, t.parent_task, t.discarded_by IS NOT NULL FROM tasks t JOIN task_blocks b ON b.blocks_on = t.id "+
		"WHERE b.task_id = ? AND "+db.BlockingSQL("t")+" ORDER BY t.id"), tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []blocker
	for rows.Next() {
		var b blocker
		if err := rows.Scan(&b.ID, &b.Parent, &b.Discarded); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func addBlock(tx *sql.Tx, tid, on int64) error {
	_, err := tx.Exec("INSERT OR IGNORE INTO task_blocks(task_id, blocks_on, created_at) VALUES (?, ?, ?)", tid, on, time.Now().Unix())
	return err
}

func removeBlock(tx *sql.Tx, tid, on int64) error {
	_, err := tx.Exec("DELETE FROM task_blocks WHERE task_id = ? AND blocks_on = ?", tid, on)
	return err
}

// reparentChildren moves tid's open children up to its own parent (or the top), and the wait tid holds on each with them.
func reparentChildren(tx *sql.Tx, tid int64, by string) error {
	var parent sql.NullInt64
	if err := tx.QueryRow("SELECT parent_task FROM tasks WHERE id = ?", tid).Scan(&parent); err != nil {
		return err
	}
	kids, err := openChildren(tx, tid)
	if err != nil {
		return err
	}
	var parentStory bool
	if parent.Valid {
		if discarded, err := db.StoryDiscarded(tx, parent.Int64); err != nil {
			return err
		} else if discarded && len(kids) > 0 {
			return refusal(fmt.Sprintf("task T%d is discarded: it cannot take new work", parent.Int64))
		}
		part, err := (db.Story{Q: tx}).Part(parent.Int64)
		if err != nil {
			return err
		}
		parentStory = part.Valid
	}
	for _, k := range kids {
		oldStory, err := storyRequest(tx, k)
		if err != nil {
			return err
		}
		if _, err := detachStoryWaits(tx, tid, k, by); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE tasks SET parent_task = ? WHERE id = ?", parent, k); err != nil {
			return err
		}
		// A person discarding a top-level request keeps its children's request as before.
		var topRequest bool
		if !parent.Valid && actor.IsPerson(by) {
			topRequest, err = (db.Story{Q: tx}).IsRoot(tid)
			if err != nil {
				return err
			}
		}
		if !topRequest {
			if _, err := moveStoryRequest(tx, k, parent.Int64, oldStory, by); err != nil {
				return err
			}
			if why, err := checkMovedStoryWaits(tx, k, parent.Int64, oldStory, by); err != nil {
				return err
			} else if why != "" {
				return refusal(why)
			}
		}
		if err := removeBlock(tx, tid, k); err != nil {
			return err
		}
		if parent.Valid && !parentStory {
			if err := addBlock(tx, parent.Int64, k); err != nil {
				return err
			}
		}
	}
	return nil
}

// linkRequest links a request to a task and refreshes whether the task reads as sent.
func linkRequest(tx *sql.Tx, tid, rid int64) error {
	if _, err := tx.Exec("INSERT OR IGNORE INTO task_requests(task_id, request_id) VALUES (?, ?)", tid, rid); err != nil {
		return err
	}
	return refreshSent(tx, tid)
}

// addSay writes the request row of a fire-and-forget say from noticeFrom to `to` that starts its own chain. A notice is born landed: nothing
// is owed on it and nothing wakes its target.
func addSay(tx *sql.Tx, to, body string, notice bool) (int64, error) {
	now := time.Now().Unix()
	state := "queued"
	var landedAt, noticeCol any
	if notice {
		state, landedAt, noticeCol = "landed", now, 1
	}
	rid, err := store.TakeRequestID(tx)
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(context.Background(), "INSERT INTO board_requests(id, ts, requester, target, body, kind, chain_depth, "+
		"state, edge_ok, landed_at, state_at, notice) VALUES(?,?,?,?,?,'say',0,?,1,?,?,?)",
		rid, now, noticeFrom, to, body, state, landedAt, now, noticeCol)
	if err != nil {
		return 0, err
	}
	_, err = store.ExecRequests(tx, "UPDATE @requests SET chain_id = ?, queue_order = ? WHERE id = ?", strconv.FormatInt(rid, 10), rid, rid)
	return rid, err
}

// closeQueuedQuietly takes a still-queued request out of the queue with no verdict, because its task ended: it closes as withdrawn,
// or as read (landed) when it has landed.
func closeQueuedQuietly(tx *sql.Tx, r linked) (closed bool, err error) {
	state := "withdrawn"
	if r.LandedAt.Valid {
		state = "landed"
	}
	now := time.Now().Unix()
	res, err := store.ExecRequests(tx, "UPDATE @requests SET state = ?, state_at = ?, queue_order = NULL WHERE id = ? AND state = 'queued'", state, now, r.ID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	var tids []int64
	if tids, err = db.IDs(tx, "SELECT task_id FROM task_requests WHERE request_id = ?", r.ID); err != nil {
		return false, err
	}
	for _, t := range tids {
		if err := refreshSent(tx, t); err != nil {
			return false, err
		}
	}
	return true, nil
}

// endTask ends a task in the transaction: its queued deliveries close quietly, and whoever opened it and `also` are told `text` in one say each,
// written in this transaction. The opener's say is typed at once; also's are notices for the digest unless the result is urgent (a done
// task that says it failed). Whoever only passed the task along (a linked delivery's asker) hears only an urgent result. The founder is told
// nothing: their result counts as unseen on requests.view, and one they ended themselves is already seen.
func endTask(tx *sql.Tx, home string, tid int64, by string, t *task, text string, urgentResult bool, also []string, omit ...string) ([]told, error) {
	reqs, err := closeDeliveries(tx, tid)
	if err != nil {
		return nil, err
	}
	if actor.IsPerson(by) {
		if err := markResultSeen(tx, by, tid); err != nil {
			return nil, err
		}
	}
	skip := map[string]bool{by: true, noticeFrom: true}
	for _, agent := range omit {
		skip[agent] = true
	}
	parentOwner := ""
	if t.Parent.Valid {
		owner, parentWaits, err := (db.Story{Q: tx}).ParentWaits(t.Parent.Int64, tid)
		switch {
		case err == nil:
			if parentWaits {
				acting, err := parentUnblockAgent(tx, t.Parent.Int64, urgentResult)
				if err != nil {
					return nil, err
				}
				if !urgentResult || acting != "" {
					skip[owner] = true
				}
				if acting != "" {
					skip[acting] = true
				}
			} else {
				parentOwner, err = db.Acting(tx, t.Parent.Int64)
				if err != nil {
					return nil, err
				}
			}
		case err != sql.ErrNoRows:
			return nil, err
		}
	}
	known := map[string]bool{}
	for _, a := range paths.ListAgents(home) {
		known[a] = true
	}
	reporter := t.reporter()
	who := []string{reporter}
	if urgentResult && parentOwner != "" {
		who = append(who, parentOwner)
	}
	for _, r := range reqs {
		if r.Kind == "task" {
			who = append(who, r.Requester)
		}
	}
	who = append(who, also...)
	isAlso := map[string]bool{}
	for _, a := range also {
		isAlso[a] = true
	}
	var out []told
	seen := map[string]bool{}
	for _, to := range who {
		if seen[to] {
			continue
		}
		seen[to] = true
		if skip[to] || !known[to] || (to != reporter && !isAlso[to] && !urgentResult) {
			continue
		}
		rid, err := addSay(tx, to, text, delivery.ClassOf(delivery.Result, false, urgentResult) == delivery.ClassBatch)
		if err != nil {
			return nil, err
		}
		if err := addEvent(tx, by, "task_end_told", kv{"task_id", tid}, kv{"request_id", rid}, kv{"to", to}); err != nil {
			return nil, err
		}
		out = append(out, told{RID: rid, To: to, Text: text})
	}
	return out, nil
}

// parentUnblockAgent is the agent the unblock path will tell of a failed child.
func parentUnblockAgent(tx *sql.Tx, tid int64, urgent bool) (string, error) {
	if !urgent {
		return "", nil
	}
	parent, err := db.GetTask(tx, tid)
	if err != nil || parent == nil || parent.Ended() || actor.IsPerson(parent.Acting) {
		return "", err
	}
	state, err := db.TaskState(tx, parent)
	if err != nil || state == "draft" {
		return "", err
	}
	return parent.Acting, nil
}

// closeDeliveries closes the task's queued requests quietly and returns the requests linked to it.
func closeDeliveries(tx *sql.Tx, tid int64) ([]linked, error) {
	reqs, err := taskRequests(tx, tid)
	if err != nil {
		return nil, err
	}
	for _, r := range reqs {
		if r.State == "queued" {
			if _, err := closeQueuedQuietly(tx, r); err != nil {
				return nil, err
			}
		}
	}
	return reqs, nil
}

// childResultNotice tells the owner of the parent how a child ended, once per finish (a reopen voids it).
func childResultNotice(tx *sql.Tx, dep *task, by string, child int64) (*told, error) {
	var parent sql.NullInt64
	var evidence, discardedBy, reason sql.NullString
	var owner string
	if err := tx.QueryRow("SELECT parent_task, done_evidence, discarded_by, discard_reason, owner FROM tasks WHERE id = ?", child).
		Scan(&parent, &evidence, &discardedBy, &reason, &owner); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if !parent.Valid || parent.Int64 != dep.ID || dep.Acting == by || actor.IsPerson(dep.Acting) { // the board tells the founder nothing
		return nil, nil
	}
	var since int64
	if err := tx.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE kind = 'reopen_task' AND "+eventTask+" = ?", child).Scan(&since); err != nil {
		return nil, err
	}
	var n int
	if err := tx.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'child_result_told' AND "+eventTask+" = ? AND json_extract(payload, '$.child') = ? AND id > ?",
		dep.ID, child, since).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, nil
	}
	var text string
	switch {
	case evidence.String != "":
		text = fmt.Sprintf("T%d done by %s: %s", child, addr.Ref(owner), strings.Join(strings.Fields(evidence.String), " "))
	case discardedBy.String != "":
		text = fmt.Sprintf("T%d discarded by %s: %s", child, addr.Ref(discardedBy.String), strings.Join(strings.Fields(reason.String), " "))
	default:
		return nil, nil
	}
	text = strings.TrimRight(text, ": ")
	if delivery.ClassOf(delivery.Result, false, delivery.Failed(evidence.String)) != delivery.ClassNow {
		return nil, nil // a child's result that did not fail is on the parent's board, not in its owner's inbox
	}
	rid, err := addSay(tx, dep.Acting, text, false)
	if err != nil {
		return nil, err
	}
	if err := linkRequest(tx, dep.ID, rid); err != nil {
		return nil, err
	}
	if err := addEvent(tx, by, "child_result_told", kv{"task_id", dep.ID}, kv{"child", child}, kv{"request_id", rid}); err != nil {
		return nil, err
	}
	return &told{RID: rid, To: dep.Acting, Text: text}, nil
}
