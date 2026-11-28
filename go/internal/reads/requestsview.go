package reads

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	decidedPage = 10
	decidedMax  = 200
	ever        = "1970-01-01T00:00:00Z"
)

// requests.view: the whole Requests tab in one reply: the founder's turn, the rows put off, what they decided, and the counts.
func (e *Env) requestsView(_ *rpc.Conn, params map[string]any) (any, error) {
	limit := int64(decidedPage)
	if v, has := params["decided_limit"]; has {
		n, ok := rpc.AsInt(v)
		if !ok || n < 1 || n > decidedMax {
			return nil, badParam(fmt.Sprintf("decided_limit is a number from 1 to %d", decidedMax), "decided_limit")
		}
		limit = n
	}
	return e.view(limit, nil, false)
}

// view is requests.view from the for_you items (nil: read them). light reads the run rows' drafts and the decided tasks as their bare rows,
// enough to tell a change of what the view shows (RequestsViewKey).
func (e *Env) view(limit int64, forYou []map[string]any, light bool) (map[string]any, error) {
	c := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: e.person(), Role: "member"}} // the person's own reads of tasks.list
	p, err := e.pending(false, forYou)
	if err != nil {
		return nil, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	all := e.proposals()
	proposals := map[string]map[string]any{}
	for _, x := range all {
		if x.waits() {
			proposals[fmt.Sprint(x.wireID)] = e.proposalView(x)
		}
	}
	turn := []map[string]any{}
	for _, r := range p.answer {
		if r["kind"] != "note" {
			turn = append(turn, r)
		}
	}
	for _, rows := range [][]map[string]any{turn, p.later} {
		for _, r := range rows {
			if err := e.viewRow(c, r, b, proposals, light); err != nil {
				return nil, err
			}
		}
	}
	decided, more, err := e.decided(c, limit, all, light)
	if err != nil {
		return nil, err
	}
	results, err := e.unseenResults(time.Now().Unix())
	if err != nil {
		return nil, err
	}
	return map[string]any{"turn": turn, "later": p.later, "decided": decided, "decided_more": more,
		"counts": map[string]any{"turn": len(turn), "unseen_results": results}}, nil
}

// viewRow adds what a row draws beyond requests.pending: its task's state and whether the founder holds its top turn, the proposal it is,
// and a run row's children.
func (e *Env) viewRow(c *rpc.Conn, r map[string]any, b *board, proposals map[string]map[string]any, light bool) error {
	r["state"], r["my_turn"], r["proposal"], r["drafts"] = nil, false, nil, []any{}
	if r["source"] == "proposal" {
		if x := proposals[fmt.Sprint(r["id"])]; x != nil {
			r["proposal"] = x
		}
	}
	tid, ok := r["task"].(int64)
	if !ok {
		return nil
	}
	t, err := queryOne(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id = ?", tid)
	if err != nil || t == nil {
		return err
	}
	st := b.state(t)
	r["state"] = st
	top, err := queryOne(e.DB, "SELECT agent FROM task_turns WHERE task_id = ? ORDER BY pos DESC LIMIT 1", tid)
	if err != nil {
		return err
	}
	r["my_turn"] = top != nil && top.str("agent") == e.person() && st != "done" && st != "discarded"
	if r["kind"] == "run" && light {
		kids, err := query(e.DB, "SELECT id, title, queued_at, done_at, discarded_at FROM tasks WHERE parent_task = ? ORDER BY id", tid)
		if err != nil {
			return err
		}
		r["drafts"] = kids
	} else if r["kind"] == "run" {
		kids, err := e.tasksList(c, map[string]any{"parent": json.Number(fmt.Sprint(tid)), "all": true, "limit": json.Number(fmt.Sprint(maxLimit))})
		if err != nil {
			return err
		}
		r["drafts"] = kids.(map[string]any)["items"]
	}
	return nil
}

// decided is the founder's newest limit decisions, newest first, of the tasks they answered and the proposals they settled, and whether
// older ones are left.
func (e *Env) decided(c *rpc.Conn, limit int64, all []proposal, light bool) ([]map[string]any, bool, error) {
	// The newest decisions by their events, once over task_turn_pop: tasks.list's decided order works it out per task.
	newest, err := query(e.DB, "SELECT "+eventTask+" AS task, MAX(id) AS at FROM events WHERE kind = 'task_turn_pop' AND agent = ? AND "+decisionSQL+
		" GROUP BY 1 HAVING task IS NOT NULL ORDER BY at DESC LIMIT ?", actor.OwnerKey, limit+1)
	if err != nil {
		return nil, false, err
	}
	more := int64(len(newest)) > limit
	ids := []any{}
	for i, r := range newest {
		if int64(i) < limit {
			ids = append(ids, json.Number(fmt.Sprint(r.i("task"))))
		}
	}
	out := []map[string]any{}
	if light {
		for _, r := range newest {
			t, err := queryOne(e.DB, "SELECT id, title, owner, queued_at, done_at, discarded_at FROM tasks WHERE id = ?", r.i("task"))
			if err != nil {
				return nil, false, err
			}
			out = append(out, map[string]any{"event": r.i("at"), "task": t})
		}
		for _, x := range all {
			out = append(out, map[string]any{"proposal": x.wireID, "state": x.state, "settled": x.settled})
		}
		return out, more, nil
	}
	if len(ids) == 0 {
		return e.settledDecisions(out, more, limit, all)
	}
	got, err := e.tasksList(c, map[string]any{"ids": ids})
	if err != nil {
		return nil, false, err
	}
	for _, it := range got.(map[string]any)["items"].([]any) {
		t := it.(map[string]any)
		d, ok := t["decided"].(map[string]any)
		if !ok {
			continue
		}
		at := fmt.Sprint(d["at"])
		shown := map[string]any{"decided": d}
		for _, k := range []string{"id", "title", "to", "state"} {
			shown[k] = t[k]
		}
		out = append(out, map[string]any{"kind": "task", "at": at, "task": shown, "proposal": nil})
	}
	return e.settledDecisions(out, more, limit, all)
}

// settledDecisions adds the proposals the founder settled to the task decisions in out and keeps the newest limit of both.
func (e *Env) settledDecisions(out []map[string]any, more bool, limit int64, all []proposal) ([]map[string]any, bool, error) {
	for _, x := range all {
		if x.state != "approved" && x.state != "rejected" && x.state != "apply_failed" {
			continue
		}
		v := e.proposalView(x)
		at, _ := v["settled"].(string)
		if at == "" {
			continue
		}
		out = append(out, map[string]any{"kind": "proposal", "at": at, "task": nil, "proposal": v})
	}
	// the newest limit of both: none left out is newer than a task the page did not read, as the page holds limit tasks newer than those
	sort.SliceStable(out, func(i, j int) bool { return out[i]["at"].(string) > out[j]["at"].(string) })
	if int64(len(out)) > limit {
		out, more = out[:limit], true
	}
	return out, more, nil
}

// RequestsViewKey is a digest of what requests.view answers the person from the for_you items, for the for_you watch: the light view,
// whose run row drafts and decided tasks are their bare rows, changes whenever the view does.
func (e *Env) RequestsViewKey(forYou []map[string]any) (string, error) {
	v, err := e.view(decidedPage, forYou, true)
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
