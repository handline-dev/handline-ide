package reads

import (
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/taskboard/attachments"
)

// msgFacts is what a page's messages show beyond their own rows, each read once for the whole page, so a longer page runs no more
// statements.
type msgFacts struct {
	sends       map[string]row  // the send operation of a message, by its id (sendID)
	tasks       map[int64]row   // a linked task, by id
	requestTask map[int64]int64 // the first task opened from a message
	reasons     map[int64]string
	runs        map[int64][]cmdruns.Run
	kept        attachments.Kept
}

func sendID(r row) string {
	return "send:" + r.str("target") + ":request:" + strconv.FormatInt(r.i("id"), 10)
}

// linkedTasks is the ids of the tasks a message row is linked to, in id order.
func linkedTasks(r row) []int64 {
	var ids []int64
	for _, s := range strings.Split(r.str("tasks"), ",") {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			ids = append(ids, n)
		}
	}
	slices.Sort(ids)
	return ids
}

// factsOf reads msgFacts for rs.
func (c *chat) factsOf(rs []row) (*msgFacts, error) {
	f := &msgFacts{sends: map[string]row{}, tasks: map[int64]row{}, requestTask: map[int64]int64{}}
	var tids, asked []any
	var sends []any
	mids := make([]int64, 0, len(rs))
	for _, r := range rs {
		mids = append(mids, r.i("id"))
		for _, t := range linkedTasks(r) {
			tids = append(tids, t)
		}
		if actor.IsPerson(r.str("requester")) && !actor.IsPerson(r.str("target")) {
			asked = append(asked, r.i("id"))
		}
		if landingIsLedger(landingOf(r)) {
			sends = append(sends, sendID(r))
		}
	}
	if len(rs) == 0 {
		return f, nil
	}
	db := c.e.DB
	if len(sends) > 0 {
		ops, err := query(db, "SELECT id, state, result_json FROM operations WHERE kind = 'send' AND id IN ("+placeholders(len(sends))+")", sends...)
		if err != nil {
			return nil, err
		}
		for _, op := range ops {
			f.sends[op.str("id")] = op
		}
	}
	if len(tids) > 0 {
		ts, err := query(db, "SELECT id, title, owner, opened_by, reporter, done_evidence, discarded_by FROM tasks WHERE id IN ("+
			placeholders(len(tids))+")", tids...)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			f.tasks[t.i("id")] = t
		}
	}
	if len(asked) > 0 {
		ts, err := query(db, "SELECT from_request, MIN(id) AS task FROM tasks WHERE from_request IN ("+placeholders(len(asked))+
			") GROUP BY from_request", asked...)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			f.requestTask[t.i("from_request")] = t.i("task")
		}
	}
	var want []queuedFor
	for _, r := range rs {
		if _, landing := receiptIn(f.sends, r); (landing == "queued" || landing == "typed") && !actor.IsPerson(r.str("target")) {
			want = append(want, queuedFor{r.str("target"), r.i("id")})
		}
	}
	var err error
	if f.reasons, err = c.e.queueReasons(want); err != nil {
		return nil, err
	}
	if f.runs, err = cmdruns.OfMessages(db, mids); err != nil {
		return nil, err
	}
	if f.kept, err = attachments.KeptOf(db, mids); err != nil {
		return nil, err
	}
	return f, nil
}
