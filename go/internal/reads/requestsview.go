package reads

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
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
	return e.oneAnswer().view(limit, nil, false)
}

// view is requests.view from the for_you items (nil: read them). light reads the decided tasks as their bare rows and adds the notes,
// enough to tell a change of what the view or requests.pending shows (RequestsViewKey).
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
	turn, alerts, notes := []map[string]any{}, []map[string]any{}, []map[string]any{}
	for _, r := range p.answer {
		switch r["need"] {
		case nil, NeedNote: // a note of the comments query, or a task's news
			notes = append(notes, r)
		case NeedAlert:
			alerts = append(alerts, r)
		default:
			turn = append(turn, r)
		}
	}
	fresh, err := e.decidedNew(time.Now().Unix())
	if err != nil {
		return nil, err
	}
	news := len(fresh)
	for _, rows := range [][]map[string]any{turn, alerts, p.later} {
		for _, r := range rows {
			if err := e.viewRow(r, b, proposals); err != nil {
				return nil, err
			}
			if r["new"] == true {
				news++
			}
		}
	}
	decided, more, err := e.decided(c, limit, all, light, fresh)
	if err != nil {
		return nil, err
	}
	by := map[string]any{}
	for _, n := range needs {
		by[n] = 0
	}
	for _, r := range turn {
		by[r["need"].(string)] = by[r["need"].(string)].(int) + 1
	}
	workspaces := map[string]any{}
	for _, r := range turn {
		if ws, ok := r["workspace"].(string); ok {
			n, _ := workspaces[ws].(int)
			workspaces[ws] = n + 1
		}
	}
	out := map[string]any{"turn": turn, "alerts": alerts, "later": p.later, "decided": decided, "decided_more": more,
		"counts": map[string]any{"turn": len(turn), "by": by, "new": news, "workspaces": workspaces}}
	if light {
		out["notes"] = notes // requests.pending shows them, so RequestsViewKey changes with them too
	}
	return out, nil
}

// rowWorkspace is the key of the workspace a row is in: its task's (taskSpace), else its asking agent's; nil for none.
func (e *Env) rowWorkspace(r map[string]any) (any, error) {
	agent, _ := r["agent"].(string)
	var where space
	if tid, ok := r["task"].(int64); ok {
		var err error
		if where, _, err = e.taskSpace(tid, agent); err != nil {
			return nil, err
		}
	} else {
		where = e.agentSpace(agent)
	}
	if where.key == "" {
		return nil, nil
	}
	return where.key, nil
}

// viewRow adds what a row draws beyond requests.pending: the workspace it is in, its task's state and whether the founder holds its top turn, the proposal it is,
// and whether it is new: its task has comments the founder has not read. Its need is turnRows'.
func (e *Env) viewRow(r map[string]any, b *board, proposals map[string]map[string]any) error {
	_, onTask := r["task"].(int64)
	r["state"], r["my_turn"], r["proposal"], r["new"] = nil, false, nil, onTask && num(r["unread"]) > 0
	ws, err := e.rowWorkspace(r)
	if err != nil {
		return err
	}
	r["workspace"] = ws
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
	return nil
}

// decided is the founder's newest limit decisions, newest first, of the tasks they answered and the proposals they settled, and whether
// older ones are left. A task's is new when it is in fresh; a proposal's never is.
func (e *Env) decided(c *rpc.Conn, limit int64, all []proposal, light bool, fresh map[int64]bool) ([]map[string]any, bool, error) {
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
		answers, err := query(e.DB, "SELECT id FROM events WHERE kind = ? ORDER BY ts DESC, id DESC LIMIT ?", db.WarningAnswerKind, limit)
		if err != nil {
			return nil, false, err
		}
		for _, r := range answers {
			out = append(out, map[string]any{"warning_answer": r.i("id")})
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
		out = append(out, map[string]any{"kind": "task", "at": at, "task": shown, "proposal": nil, "warning": nil, "new": fresh[num(t["id"])]})
	}
	return e.settledDecisions(out, more, limit, all)
}

// settledDecisions adds the proposals the founder settled and the warnings they answered to the task decisions in out and keeps the
// newest limit of all.
func (e *Env) settledDecisions(out []map[string]any, more bool, limit int64, all []proposal) ([]map[string]any, bool, error) {
	for _, x := range all {
		if x.state != "approved" && x.state != "rejected" {
			continue
		}
		v := e.proposalView(x)
		at, _ := v["settled"].(string)
		if at == "" {
			continue
		}
		out = append(out, map[string]any{"kind": "proposal", "at": at, "task": nil, "proposal": v, "warning": nil, "new": false})
	}
	answers, err := e.warningAnswers(limit + 1)
	if err != nil {
		return nil, false, err
	}
	out = append(out, answers...)
	// the newest limit of all: none left out is newer than a task the page did not read, as the page holds limit tasks newer than those
	sort.SliceStable(out, func(i, j int) bool { return out[i]["at"].(string) > out[j]["at"].(string) })
	if int64(len(out)) > limit {
		out, more = out[:limit], true
	}
	return out, more, nil
}

// RequestsViewKey is a digest of what requests.view and the answer of requests.pending show the person from the for_you items, for the
// for_you watch: the light view, whose decided tasks are their bare rows and which carries the notes, changes whenever either does.
func (e *Env) RequestsViewKey(forYou []map[string]any) (string, error) {
	v, err := e.oneAnswer().view(decidedPage, forYou, true)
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

// warningAnswers is the founder's newest limit answers to warnings on their turn (db.WarningAnswerKind), as decisions.
func (e *Env) warningAnswers(limit int64) ([]map[string]any, error) {
	rows, err := query(e.DB, "SELECT ts, payload FROM events WHERE kind = ? AND json_valid(payload) ORDER BY ts DESC, id DESC LIMIT ?", db.WarningAnswerKind, limit)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var w map[string]any
		if err := json.Unmarshal([]byte(r.str("payload")), &w); err != nil {
			continue
		}
		if err := e.titleLooks(w); err != nil {
			return nil, err
		}
		at := ts(r.i("ts"))
		w["id"], w["at"] = w["warning"], at
		delete(w, "warning")
		out = append(out, map[string]any{"kind": "warning", "at": at, "task": nil, "proposal": nil, "warning": w, "new": false})
	}
	return out, nil
}

// titleLooks gives each look of an answered step-down offer its task's title, as agent.review does; "" for a task gone.
func (e *Env) titleLooks(w map[string]any) error {
	review, _ := w["review"].(map[string]any)
	looks, _ := review["looks"].([]any)
	ids := make([]any, 0, len(looks))
	for _, l := range looks {
		if look, ok := l.(map[string]any); ok {
			ids = append(ids, num(look["task"]))
		}
	}
	if len(ids) == 0 {
		return nil
	}
	rows, err := query(e.DB, "SELECT id, title FROM tasks WHERE id IN (?"+strings.Repeat(", ?", max(0, len(ids)-1))+")", ids...)
	if err != nil {
		return err
	}
	titles := make(map[int64]string, len(rows))
	for _, r := range rows {
		titles[r.i("id")] = r.str("title")
	}
	for _, l := range looks {
		if look, ok := l.(map[string]any); ok {
			look["title"] = titles[num(look["task"])]
		}
	}
	return nil
}
