package taskwrites

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/ownercomments"
)

// discardMethod is task.discard: anyone's call, with a one-line reason its opener, assignee and asker are told; the founder's is optional.
// tasks in place of task is a batch, one event and one chat card; reasons gives a task its own reason over reason.
func discardMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		if _, batch := p["tasks"]; batch {
			return discardBatch(c, p, home, tell)
		}
		reason, err := optionalReason(p)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(reason) == "" && c.Caller.Role != "owner" {
			_, err := text(p, "reason")
			return nil, err
		}
		return discard(c, p, home, tell, reason)
	}
}

// allLanded is whether every open request on a task has landed in its agent's session (none is still waiting to be typed); false for none.
func allLanded(live []linked) bool {
	for _, r := range live {
		if !r.LandedAt.Valid && r.State != "landed" {
			return false
		}
	}
	return len(live) > 0
}

// optionalReason is the reason param, "" when absent; one that is not text is refused. Who may leave it out is the caller's rule.
func optionalReason(p map[string]any) (string, error) {
	switch v := p["reason"].(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	}
	return "", rpc.BadParam("reason is text", "reason")
}

// discard throws one task away (discardOne) and does its telling once that commits.
func discard(c *rpc.Conn, p map[string]any, home string, tell Teller, reason string) (any, error) {
	tid, err := taskID(p)
	if err != nil {
		return nil, err
	}
	by := c.Caller.Actor()
	confirmed, err := confirmRequestWork(p)
	if err != nil {
		return nil, err
	}
	var (
		done     []*discarded
		answered []Popped
	)
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		tids, err := expandDiscardRequests(tx, []int64{tid}, by, confirmed, nil)
		if err != nil {
			return nil, err
		}
		drafts, err := draftsOf(tx, tids)
		if err != nil {
			return nil, err
		}
		batch := ""
		if len(tids) > 1 {
			batch = newBatchID()
		}
		var lines []string
		if done, lines, err = discardMany(tx, home, tell, by, tids, reason, nil, batch); err != nil {
			return nil, err
		}
		if answered, err = answerDrafts(tx, home, tell, by, "Discarded", drafts); err != nil {
			return nil, err
		}
		return accepted(saidWith(strings.Join(lines, "\n"), answered), nil), nil
	})
	if err == nil {
		for _, d := range done {
			d.tell(home, tell, by)
		}
		for _, p := range answered {
			p.tell(tell)
		}
	}
	return out, err
}

// discardBatch is task.discard of several tasks in one call: all of them or none, with one discard_batch event listing each task, its title,
// its reason and the requests it withdrew, shown as one card in its author's chat.
func discardBatch(c *rpc.Conn, p map[string]any, home string, tell Teller) (any, error) {
	tids, err := taskIDs(p, "tasks")
	if err != nil {
		return nil, err
	}
	reason, err := optionalReason(p)
	if err != nil {
		return nil, err
	}
	each := map[int64]string{}
	if v, ok := p["reasons"]; ok && v != nil {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, rpc.BadParam("reasons is an object of task number to reason", "reasons")
		}
		for k, r := range m {
			tid, err := strconv.ParseInt(strings.TrimPrefix(k, "T"), 10, 64)
			why, isText := r.(string)
			if err != nil || !isText {
				return nil, rpc.BadParam("reasons is an object of task number to reason", "reasons")
			}
			each[tid] = why
		}
	}
	by := c.Caller.Actor()
	confirmed, err := confirmRequestWork(p)
	if err != nil {
		return nil, err
	}
	batch := newBatchID()
	var (
		done     []*discarded
		answered []Popped
	)
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		tids, err = expandDiscardRequests(tx, tids, by, confirmed, each)
		if err != nil {
			return nil, err
		}
		drafts, err := draftsOf(tx, tids)
		if err != nil {
			return nil, err
		}
		var lines []string
		if done, lines, err = discardMany(tx, home, tell, by, tids, reason, each, batch); err != nil {
			return nil, err
		}
		if answered, err = answerDrafts(tx, home, tell, by, "Discarded", drafts); err != nil {
			return nil, err
		}
		return accepted(saidWith(strings.Join(lines, "\n"), answered), map[string]any{"batch": batch}), nil
	})
	if err == nil {
		for _, d := range done {
			d.tell(home, tell, by)
		}
		for _, p := range answered {
			p.tell(tell)
		}
	}
	return out, err
}

func discardMany(tx *sql.Tx, home string, tell Teller, by string, tids []int64, reason string, each map[int64]string, batch string) ([]*discarded, []string, error) {
	var done []*discarded
	var lines []string
	var cards []any
	var holds *holdBatch
	if batch != "" {
		holds = &holdBatch{}
	}
	for _, tid := range tids {
		why := reason
		if r, ok := each[tid]; ok {
			why = r
		}
		d, err := discardOne(tx, home, tell, by, tid, why, batch, holds)
		if err != nil {
			return nil, nil, err
		}
		done = append(done, d)
		cards = append(cards, jsontext.Pairs{{K: "task_id", V: tid}, {K: "title", V: d.title}, {K: "reason", V: d.reason}, {K: "withdrew", V: d.withdrew}})
		lines = append(lines, d.said)
	}
	if holds != nil {
		held, err := holds.finish(tx, tell, by)
		if err != nil {
			return nil, nil, err
		}
		if len(done) > 0 {
			done[0].notes = append(done[0].notes, held.Notices...)
			done[0].freed = append(done[0].freed, held.Moved...)
			done[0].after = append(done[0].after, held.After...)
		}
		if err := addEvent(tx, by, "discard_batch", kv{"batch", batch}, kv{"tasks", cards}); err != nil {
			return nil, nil, err
		}
	}
	return done, lines, nil
}

func newBatchID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// discarded is what discardOne leaves for the telling after the commit.
type discarded struct {
	tid           int64
	title, reason string
	said, owner   string
	notes         []told
	freed         []string
	after         []func()
	cancelled     []Retired
	withdrew      []any // the requests it closed, as the record keeps them
	sayStop       bool
}

func (d *discarded) tell(home string, tell Teller, by string) {
	_ = ownercomments.Forget(home, d.tid)
	for _, after := range d.after {
		after()
	}
	if d.owner != "" && tell != nil {
		tell.Cancelled(d.tid, by, d.owner, d.sayStop, d.cancelled)
		tell.Discarded(d.owner, d.notes, d.freed)
	}
}

// discardOne throws a task away before it is done: refused while a child is open, while it waits on an open
// blocker, or while a request is still out on it - unless the founder discards it, which withdraws the
// open requests instead. What follows the commit - the says typed, the owner's next task
// - is the Teller's (discarded.tell). batch names the batch this
// discard is one of, "" for none.
func discardOne(tx *sql.Tx, home string, tell Teller, by string, tid int64, reason, batch string, holds *holdBatch) (*discarded, error) {
	d := &discarded{tid: tid}
	t, err := getTask(tx, tid)
	if err != nil {
		return nil, err
	}
	if err := discardable(tx, home, by, tid, t); err != nil {
		return nil, err
	}
	who, err := asker(tx, t)
	if err != nil {
		return nil, err
	}
	said := strings.TrimSpace(textsafe.Oneline(reason))
	if said == "" && actor.IsPerson(by) {
		said = "Discarded" // a person needs no reason
	}
	if said == "" {
		return nil, refusal("discarding needs a one-line reason")
	}
	fromAbove := actor.IsPerson(by) // live children outlive a parent a person clears: they move up
	kids, err := openChildren(tx, tid)
	if err != nil {
		return nil, err
	}
	if len(kids) > 0 && !fromAbove {
		return nil, refusal(fmt.Sprintf("task T%d still has open child tasks (%s) - deal with them first", tid, taskList(kids)))
	}
	blockers, err := discardBlockers(tx, tid, by, fromAbove)
	if err != nil {
		return nil, err
	}
	reqs, err := taskRequests(tx, tid)
	if err != nil {
		return nil, err
	}
	var live []linked
	for _, r := range reqs {
		if r.asks() {
			live = append(live, r)
		}
	}
	helperRequests := len(live) > 0
	for _, r := range live {
		origin, err := paths.StandsInFor(tx, r.Target)
		if err != nil {
			return nil, err
		}
		if origin == "" || origin != by {
			helperRequests = false
			break
		}
	}
	verdict := CancelVerdict
	if !actor.IsPerson(by) {
		verdict = fmt.Sprintf("withdrawn by %s: %s", addr.Ref(by), said)
	}
	stops := actor.IsPerson(by) || helperRequests
	// A request that already landed is held by its agent and no cancel can take it back: the asker or a person discards the task
	// all the same, the hold ends with it and the holder is told.
	var holders []string
	if (actor.IsPerson(by) || by == who || helperRequests) && allLanded(live) {
		for _, r := range live {
			holders = append(holders, r.Target)
		}
		live = nil
	}
	inHand := false
	var withdrew []any
	if stops && len(live) > 0 { // the open requests are cancelled instead of refusing
		if inHand, withdrew, err = cancelLive(tx, d, t, live, by, verdict); err != nil {
			return nil, err
		}
	} else if len(live) > 0 {
		return nil, openRequestsRefusal(tx, tid, who, live)
	}
	res, err := tx.Exec("UPDATE tasks SET discarded_by = ?, discarded_at = ?, discard_reason = ? WHERE id = ? AND "+openSQL, by, time.Now().Unix(), said, tid)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec("UPDATE tasks SET sent_at = NULL WHERE id = ?", tid); err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, refusal(fmt.Sprintf("task T%d was done or discarded by someone else just now", tid))
	}
	if err := endHeld(tx, tid); err != nil {
		return nil, err
	}
	return d, finishDiscard(tx, d, home, tell, by, t, said, batch, who, inHand, withdrew, holders, blockers, holds)
}

// finishDiscard records the discard and ends the task: the event, the telling of everyone it touched, its blocks and its children.
func finishDiscard(tx *sql.Tx, d *discarded, home string, tell Teller, by string, t *task, said, batch, who string, inHand bool, withdrew []any, holders []string, blockers []blocker, holds *holdBatch) error {
	tid := t.ID
	payload := []kv{{"task_id", tid}, {"reason", said}}
	if d.withdrew = withdrew; len(withdrew) > 0 {
		payload = append(payload, kv{"withdrew", withdrew})
	}
	if batch != "" {
		payload = append(payload, kv{"batch", batch})
	}
	if err := addEvent(tx, by, "discard_task", payload...); err != nil {
		return err
	}
	byWord := addr.Ref(by)
	var also []string
	if !inHand {
		also = append(also, t.Owner)
	}
	also = append(also, who, t.OpenedBy)
	also = append(also, holders...)
	var omit []string
	origin, err := paths.StandsInFor(tx, t.Acting)
	if err != nil {
		return err
	}
	if origin != "" {
		state, err := db.GetAgentState(tx, t.Acting)
		if err != nil {
			return err
		}
		if _, open := state.Session(); !open {
			omit = append(omit, t.Acting)
			d.sayStop = false
		}
	}
	stack, err := clearStack(tx, tid, by, "")
	if err != nil {
		return err
	}
	also = append(also, stack...)
	const notUrgent = false
	ended, err := endTask(tx, home, tid, by, t, strings.TrimRight(fmt.Sprintf("T%d discarded by %s: %s", tid, byWord, said), ": "), notUrgent, also, omit...)
	if err != nil {
		return err
	}
	d.notes = ended
	for _, b := range blockers { // only the founder gets here with any: the wait ends with the task
		if err := removeBlock(tx, tid, b.ID); err != nil {
			return err
		}
	}
	if err := reparentChildren(tx, tid, by); err != nil {
		return err
	}
	if t.Parent.Valid {
		freed, err := db.SyncStoryAncestors(tx, t.Parent.Int64, by)
		if err != nil {
			return err
		}
		d.freed = append(d.freed, freed...)
	}
	if holds != nil {
		if err := holds.collect(tx, tid, by, said); err != nil {
			return err
		}
	} else {
		held, err := HoldOnDiscard(tx, tell, tid, by, said)
		if err != nil {
			return err
		}
		d.notes, d.freed, d.after = append(d.notes, held.Notices...), append(d.freed, held.Moved...), held.After
	}
	d.owner = t.Acting
	d.title, d.reason, d.said = t.Title, said, fmt.Sprintf("task T%d discarded by %s: %s", tid, addr.Ref(by), said)
	return nil
}
