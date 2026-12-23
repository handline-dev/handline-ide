package reads

import (
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/taskboard/attachments"
)

// msgFacts is what a page's messages show beyond their own rows, each read once for the whole page, so a longer page runs no more
// statements.
type msgFacts struct {
	sends       map[string]row   // the send operation of a message, by its id (sendID)
	tasks       map[int64]row    // a linked task, by id
	requestTask map[int64]int64  // the first task opened from a message
	parents     map[int64]string // the first words of the message a message answers, by the answer's id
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
		keys := sqltext.Marks(len(sends))
		ops, err := query(db, "WITH wanted(id) AS (SELECT name FROM cursors WHERE name IN ("+keys+") "+
			"UNION SELECT id FROM operations WHERE kind = 'send' AND id IN ("+keys+")) "+
			"SELECT wanted.id, operations.state, operations.result_json, cursors.row_id FROM wanted "+
			"LEFT JOIN operations ON operations.id = wanted.id AND operations.kind = 'send' "+
			"LEFT JOIN cursors ON cursors.name = wanted.id", append(sends, sends...)...)
		if err != nil {
			return nil, err
		}
		for _, op := range ops {
			f.sends[op.str("id")] = op
		}
	}
	if len(tids) > 0 {
		ts, err := query(db, "SELECT id, title, owner, opened_by, reporter, done_evidence, discarded_by FROM tasks WHERE id IN ("+
			sqltext.Marks(len(tids))+")", tids...)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			f.tasks[t.i("id")] = t
		}
	}
	if len(asked) > 0 {
		ts, err := query(db, "SELECT from_request, MIN(id) AS task FROM tasks WHERE from_request IN ("+sqltext.Marks(len(asked))+
			") GROUP BY from_request", asked...)
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			f.requestTask[t.i("from_request")] = t.i("task")
		}
	}
	var err error
	if f.parents, err = c.e.parentWords(rs); err != nil {
		return nil, err
	}
	var want []queuedFor
	for _, r := range rs {
		if _, landing := receiptIn(f.sends, r); (landing == "queued" || landing == "typed") && !actor.IsPerson(r.str("target")) {
			want = append(want, queuedFor{r.str("target"), r.i("id")})
		}
	}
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

// parentMax is how many characters of a message's parent it carries.
const parentMax = 300

// parentWords is the first parentMax characters of each message's parent, by the message's id. A parent that is a person's chat with an
// agent (requestref.OthersChatSQL) is given only on a message of that same chat, which is hidden from the same readers.
func (e *Env) parentWords(rs []row) (map[int64]string, error) {
	var ids []any
	for _, r := range rs {
		if p := r.i("parent_id"); p != 0 {
			ids = append(ids, p)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ps, err := query(e.DB, "SELECT id, requester, target, kind, substr(body, 1, ?) AS words FROM requests WHERE id IN ("+sqltext.Marks(len(ids))+")",
		append([]any{parentMax}, ids...)...)
	if err != nil {
		return nil, err
	}
	parents := map[int64]row{}
	for _, p := range ps {
		parents[p.i("id")] = p
	}
	out := map[int64]string{}
	for _, r := range rs {
		p := parents[r.i("parent_id")]
		if p == nil {
			continue
		}
		if person := chatPerson(p); person != "" && person != chatPerson(r) {
			continue
		}
		out[r.i("id")] = p.str("words")
	}
	return out, nil
}

// chatPerson is the person whose own chat with an agent request r is part of, the only one who reads it; "" for any other request.
func chatPerson(r row) string {
	from, to := r.str("requester"), r.str("target")
	switch {
	case r.str("kind") != "say" || actor.IsPerson(from) == actor.IsPerson(to):
		return ""
	case actor.IsPerson(from):
		return from
	}
	return to
}
