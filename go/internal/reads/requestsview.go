package reads

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	decidedPage = 10
	decidedMax  = 200
)

// requests.view: the whole Requests tab in one reply: the founder's turn, the rows put off, what they decided, and the counts.
func (e *Env) requestsView(_ *rpc.Conn, params map[string]any) (any, error) {
	limit := int64(decidedPage)
	if v, has := params["decided_limit"]; has {
		n, ok := rpc.AsInt(v)
		if !ok || n < 1 || n > decidedMax {
			return nil, rpc.BadParam(fmt.Sprintf("decided_limit is a number from 1 to %d", decidedMax), "decided_limit")
		}
		limit = n
	}
	return e.oneAnswer().view(limit, nil, false)
}

// view is requests.view from the for_you items (nil: read them). light reads the decided tasks as their bare rows, enough to tell a
// change of what the view shows (RequestsViewKey).
func (e *Env) view(limit int64, forYou []map[string]any, light bool) (map[string]any, error) {
	c := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: e.person(), Role: "member"}} // the person's own reads of tasks.list
	p, err := e.pending(forYou)
	if err != nil {
		return nil, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	inProgress, err := e.requestProgressRows(b)
	if err != nil {
		return nil, err
	}
	all := e.visibleProposals()
	proposals := map[string]map[string]any{}
	for _, x := range all {
		if x.waits() || e.running(x) {
			proposals[fmt.Sprint(x.wireID)] = e.proposalView(x)
		}
	}
	turn, alerts, running := []map[string]any{}, []map[string]any{}, []map[string]any{}
	for _, r := range p.answer {
		switch r["need"] {
		case NeedNote: // a task's news
		case NeedAlert:
			alerts = append(alerts, r)
		case NeedRunning:
			running = append(running, r)
		default:
			turn = append(turn, r)
		}
	}
	loginRows, err := e.loginRequestRows()
	if err != nil {
		return nil, err
	}
	turn = append(turn, loginRows...)
	stopped, err := e.stoppedAgentRows(turn, loginRows)
	if err != nil {
		return nil, err
	}
	turn = append(turn, stopped...)
	if len(loginRows)+len(stopped) > 0 {
		sort.SliceStable(turn, func(i, j int) bool { return turn[i]["last_at"].(string) > turn[j]["last_at"].(string) })
	}
	fresh, err := e.decidedNew(time.Now().Unix())
	if err != nil {
		return nil, err
	}
	endedAll, err := e.endedRequests(time.Now().Unix(), b)
	if err != nil {
		return nil, err
	}
	ended, seenEnded := []map[string]any{}, []endedRequest{}
	excluded := []int64{}
	for _, request := range inProgress {
		delete(fresh, request["task"].(int64))
	}
	for _, x := range endedAll {
		delete(fresh, x.root)
		if x.unseen {
			ended = append(ended, x.view())
			excluded = append(excluded, x.root)
		} else {
			seenEnded = append(seenEnded, x)
		}
	}
	seenEnded, err = e.withoutDecidedRequests(seenEnded)
	if err != nil {
		return nil, err
	}
	news := len(fresh) + len(ended)
	for _, rows := range [][]map[string]any{turn, alerts, running, p.later} {
		for _, r := range rows {
			if err := e.viewRow(r, b, proposals); err != nil {
				return nil, err
			}
		}
	}
	for _, r := range slices.Concat(turn, alerts) { // a row put off is in no count
		if r["new"] == true {
			news++
		}
	}
	decided, more, err := e.decided(c, limit, all, light, fresh, seenEnded, excluded)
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
	out := map[string]any{"turn": turn, "alerts": alerts, "running": running, "later": p.later, "in_progress": inProgress, "ended": ended, "decided": decided, "decided_more": more,
		"counts": map[string]any{"turn": len(turn), "by": by, "new": news, "workspaces": workspaces}}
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

// viewRow adds what a row draws beyond its turn: the workspace it is in, its task's state and whether the founder holds its top turn, the proposal it is,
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
func (e *Env) decided(c *rpc.Conn, limit int64, all []proposal, light bool, fresh map[int64]bool, seenEnded []endedRequest, excluded []int64) ([]map[string]any, bool, error) {
	// The newest decisions by their events, once over the decision events: tasks.list's decided order works it out per task.
	args := []any{e.person()}
	var omit sqltext.SQL
	if len(excluded) > 0 {
		omit = " AND " + eventTask + " NOT IN (" + sqltext.Marks(len(excluded)) + ")"
		args = append(args, anySlice(excluded)...)
	}
	args = append(args, limit+1)
	newest, err := query(e.DB, "SELECT "+eventTask+" AS task, MAX(id) AS at FROM events WHERE agent = ? AND "+decisionSQL+omit+
		" GROUP BY 1 HAVING task IS NOT NULL ORDER BY at DESC LIMIT ?", args...)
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
		answers, err := query(e.DB, "SELECT id FROM events WHERE kind = ? AND agent = ? ORDER BY ts DESC, id DESC LIMIT ?", db.WarningAnswerKind, e.person(), limit)
		if err != nil {
			return nil, false, err
		}
		for _, r := range answers {
			out = append(out, map[string]any{"warning_answer": r.i("id")})
		}
		return out, more, nil
	}
	if len(ids) == 0 {
		return e.settledDecisions(out, more, limit, all, seenEnded)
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
	return e.settledDecisions(out, more, limit, all, seenEnded)
}

// settledDecisions adds the proposals the founder settled and the warnings they answered to the task decisions in out and keeps the
// newest limit of all.
func (e *Env) settledDecisions(out []map[string]any, more bool, limit int64, all []proposal, seenEnded []endedRequest) ([]map[string]any, bool, error) {
	for _, x := range all {
		if x.state != "approved" && x.state != "rejected" || e.running(x) {
			continue
		}
		v := e.proposalView(x)
		at, _ := v["settled"].(string)
		if at == "" {
			continue
		}
		out = append(out, map[string]any{"kind": "proposal", "at": at, "task": nil, "proposal": v, "warning": nil, "new": false})
	}
	for _, x := range seenEnded {
		out = append(out, map[string]any{"kind": "request", "at": ts(x.at), "task": nil, "proposal": nil, "warning": nil, "request": x.view(), "new": false})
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

// RequestsViewKey is a digest of what requests.view shows the person from the for_you items, for the for_you watch: the light view,
// whose decided tasks are their bare rows, changes whenever the view does.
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

// RequestsNow is what requests.view (at decided_limit 10) answers the person now from the for_you items, which the for_you event that
// ends a change of it carries (RequestsChange).
func (e *Env) RequestsNow(forYou []map[string]any) (map[string]any, error) {
	const light = false
	return e.oneAnswer().view(decidedPage, forYou, light)
}

// warningAnswers is the person's newest limit answers to warnings on their turn (db.WarningAnswerKind), as decisions.
func (e *Env) warningAnswers(limit int64) ([]map[string]any, error) {
	rows, err := query(e.DB, "SELECT ts, payload FROM events WHERE kind = ? AND agent = ? AND json_valid(payload) ORDER BY ts DESC, id DESC LIMIT ?", db.WarningAnswerKind, e.person(), limit)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		var p struct{ Warning, Title, Answer string }
		if err := json.Unmarshal([]byte(r.str("payload")), &p); err != nil {
			continue
		}
		at := ts(r.i("ts"))
		w := map[string]any{"id": p.Warning, "title": p.Title, "answer": p.Answer, "at": at}
		out = append(out, map[string]any{"kind": "warning", "at": at, "task": nil, "proposal": nil, "warning": w, "new": false})
	}
	return out, nil
}
