package reads

import (
	"sort"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	lineShown  = 60 // characters of a request that a listing row prints
	dealtShown = 20
)

// inboxQueue is inbox.queue (hl inbox): whose inbox it is and what the command prints of it. An
// agent's is the head of its queue, with its whole history under all; the founder's is the mailbox folded to a line per agent, with
// what was already dealt with under all. With wait_s the call holds until something newer than since waits there.
func (e *Env) inboxQueue(c *rpc.Conn, params map[string]any) (any, error) {
	caller := c.Caller.Actor()
	whose := caller
	if w, err := optStr(params, "whose"); err != nil {
		return nil, err
	} else if w != nil {
		whose = *w
	}
	all, err := rpc.OptBool(params, "all")
	if err != nil {
		return nil, err
	}
	var since int64
	if s, err := optInt(params, "since"); err != nil {
		return nil, err
	} else if s != nil {
		since = *s
	}
	wait, err := optInt(params, "wait_s")
	if err != nil || (wait != nil && (*wait < 0 || *wait > maxWaitS)) {
		return nil, rpc.BadParam("wait_s is an integer from 0 to 600", "wait_s")
	}
	if why := listingRefusal(caller, whose, c.Caller.Role == "owner"); why != "" {
		return nil, rpc.Refused(why, "listing", "")
	}
	var until time.Time
	if wait != nil {
		until = time.Now().Add(time.Duration(*wait) * time.Second)
	}
	for {
		newest, err := e.newestWaiting(whose)
		if err != nil {
			return nil, err
		}
		held := newest <= since && wait != nil && time.Now().Before(until)
		if held {
			select {
			case <-c.Done():
				held = false
			case <-time.After(pollEvery):
			}
		}
		if !held && actor.IsPerson(whose) {
			return e.For(whose).founderQueue(all)
		} else if !held {
			return e.agentQueue(whose, newest, all)
		}
	}
}

// listingRefusal is why caller may not list whose messages, "" when it may. An owner and whose itself may.
func listingRefusal(caller, whose string, owner bool) string {
	if caller == whose || owner {
		return ""
	}
	return caller + " may not list " + whose + "'s messages: only " + whose + " and the human may. " +
		"`hl read <id>` shows one request by number."
}

// newestWaiting is the number of the newest thing that waits in whose inbox, 0 for nothing: for the founder a mailbox row, for an agent a
// request no state has settled.
func (e *Env) newestWaiting(whose string) (int64, error) {
	if !actor.IsPerson(whose) {
		r, err := queryOne(e.DB, "SELECT COALESCE(MAX(id), 0) AS newest FROM requests WHERE target = ? AND edge_ok AND state NOT IN "+
			"('landed', 'denied', 'withdrawn', 'replaced')", whose)
		return r.i("newest"), err
	}
	rows, err := e.For(whose).mailboxRows()
	var newest int64
	for _, m := range rows {
		newest = max(newest, m.id)
	}
	return newest, err
}

func (e *Env) agentQueue(whose string, newest int64, all bool) (any, error) {
	held, err := e.heldRequests(whose)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"whose": whose, "newest": newest, "head": nil, "on_hold": held}
	first, err := db.EffectiveHead(e.DB, whose) // a request whose task waits on another does not hold the queue
	if err != nil {
		return nil, err
	}
	if first != nil && first.Kind.String == "task" && e.Delivery != nil {
		// A task held for a fresh session is not shown, nor what waits behind it: the agent would take it up in the session it is to
		// leave. A failed read shows the head, as before the hold.
		if fresh, err := e.Delivery.FreshHeld(e.DB, whose, first.ID); err == nil && fresh {
			out["fresh_held"] = map[string]any{"id": first.ID, "name": first.Name(e.DB)}
			first = nil
		}
	}
	if first != nil {
		depth, err := db.QueueDepth(e.DB, whose)
		if err != nil {
			return nil, err
		}
		depth -= len(held)
		closes := "`hl say " + first.Requester + " --parent <id> \"<answer>\"` answers it"
		if first.Kind.String == "task" {
			if closes, err = states.AnswerVerb(e.DB, first); err != nil {
				return nil, err
			}
		}
		out["head"] = map[string]any{"id": first.ID, "name": first.Name(e.DB), "requester": first.Requester, "chain_depth": first.ChainDepth, "body": first.Body,
			"more_waiting": depth - 1, "more_waiting_line": states.MoreWaiting(first.Kind.String, depth-1), "how_to_close": closes}
	}
	held, err = e.heldUnsentTasks(whose, held)
	if err != nil {
		return nil, err
	}
	out["on_hold"] = held
	if all {
		rows, err := query(e.DB, "SELECT id, ref, requester, state, chain_depth, body FROM requests WHERE target = ? AND edge_ok ORDER BY id", whose)
		if err != nil {
			return nil, err
		}
		history := []any{}
		for _, r := range rows {
			history = append(history, map[string]any{"id": r.i("id"), "name": db.MsgNameOf(e.DB, r.str("ref")), "requester": r.str("requester"), "state": r.str("state"),
				"chain_depth": r.i("chain_depth"), "line": textsafe.Cut(oneline(r.str("body")), lineShown)})
		}
		out["history"] = history
	}
	return out, nil
}

// heldUnsentTasks adds blocked tasks whose brief is kept until a delivery is placed.
func (e *Env) heldUnsentTasks(whose string, held []any) ([]any, error) {
	tasks, err := db.OpenTasksOf(e.DB, whose)
	if err != nil {
		return nil, err
	}
	listed := make(map[int64]bool, len(held))
	for _, row := range held {
		listed[row.(map[string]any)["task"].(int64)] = true
	}
	var board *board
	for _, task := range tasks {
		if !task.QueuedBy.Valid || listed[task.ID] {
			continue
		}
		delivery, err := db.LiveDelivery(e.DB, task.ID, whose)
		if err != nil {
			return nil, err
		}
		if delivery != nil {
			continue
		}
		waits, err := db.TaskWaits(e.DB, task.ID)
		if err != nil {
			return nil, err
		}
		if !waits {
			continue
		}
		rid, _, _, err := db.TaskBrief(e.DB, task.ID)
		if err != nil {
			return nil, err
		}
		if rid == 0 {
			continue
		}
		if board == nil {
			if board, err = e.loadBoard(); err != nil {
				return nil, err
			}
		}
		on := []any{}
		for _, id := range board.waits.waitsOn(task.ID) {
			on = append(on, id)
		}
		held = append(held, map[string]any{"id": rid, "name": db.MsgName(e.DB, rid), "task": task.ID, "on": on})
	}
	return held, nil
}

// heldRequests are the agent's routed requests whose task waits (db.HeadTaskBlocked), oldest first, each with the task that waits and the
// open tasks it waits on (none when it waits on an ask the agent sent).
func (e *Env) heldRequests(whose string) ([]any, error) {
	rows, err := db.QueuedFor(e.DB, whose)
	if err != nil {
		return nil, err
	}
	out := []any{}
	var b *board // read at the first request that waits
	for _, r := range rows {
		if r.Kind.String == "say" {
			continue
		}
		if waits, err := db.HeadTaskBlocked(e.DB, whose, r); err != nil || !waits {
			if err != nil {
				return nil, err
			}
			continue
		}
		tasks, err := db.TasksForRequest(e.DB, r.ID)
		if err != nil {
			return nil, err
		}
		if b == nil && len(tasks) > 0 {
			if b, err = e.loadBoard(); err != nil {
				return nil, err
			}
		}
		task, on := int64(0), []any{}
		for _, t := range tasks {
			ids := b.waits.waitsOn(t.ID)
			if task == 0 || len(ids) > 0 && len(on) == 0 {
				task = t.ID
			}
			if len(on) == 0 {
				for _, id := range ids {
					on = append(on, id)
				}
			}
		}
		out = append(out, map[string]any{"id": r.ID, "name": r.Name(e.DB), "task": task, "on": on})
	}
	return out, nil
}

// founderQueue is the founder's mailbox as `hl inbox` lists it: a line per agent that stands for everything it sent
// and the founder has not seen, a decision keeping its own line.
func (e *Env) founderQueue(all bool) (any, error) {
	rows, err := e.mailboxRows()
	if err != nil {
		return nil, err
	}
	type line struct {
		mailbox
		unread int
	}
	var lines []line
	folded := map[string]int{} // sender -> its folded line
	var newest int64
	for _, m := range rows {
		newest = max(newest, m.id)
		cr, err := queryOne(e.DB, "SELECT row_id FROM cursors WHERE name = ?", db.ForYouSeenOf(e.person())+m.from)
		if err != nil {
			return nil, err
		}
		if m.id <= cr.i("row_id") && m.comment == 0 {
			continue
		}
		at, has := folded[m.from]
		switch {
		case m.gate:
			lines = append(lines, line{m, 1})
		case !has:
			folded[m.from] = len(lines)
			lines = append(lines, line{m, 1})
		default:
			if l := lines[at]; m.ts > l.ts || (m.ts == l.ts && m.id > l.id) {
				lines[at].mailbox = m
			}
			lines[at].unread++
		}
	}
	sort.SliceStable(lines, func(i, j int) bool {
		a, b := lines[i], lines[j]
		switch {
		case a.gate != b.gate:
			return a.gate
		case a.ts != b.ts:
			return a.ts < b.ts
		}
		return a.id < b.id
	})
	shown := []any{}
	listed := map[int64]bool{}
	for _, l := range lines {
		kind := l.kind
		if kind == "" {
			kind = "ask"
		}
		listed[l.id] = true
		shown = append(shown, map[string]any{"id": l.id, "name": db.MsgNameOf(e.DB, l.ref), "from": l.from, "kind": kind, "decision": l.gate, "answer": false,
			"line": textsafe.Cut(oneline(firstLine(l.body)), lineShown), "unread": l.unread})
	}
	out := map[string]any{"whose": e.person(), "newest": newest, "head": nil, "waiting": len(rows), "lines": shown}
	if !all {
		return out, nil
	}
	done, err := query(e.DB, "SELECT id, ref, requester, target, state, body, "+reasonSQL+" FROM requests "+
		"WHERE (target = ? OR requester = ?) AND state != 'queued' ORDER BY id DESC LIMIT ?", e.person(), e.person(), dealtShown)
	if err != nil {
		return nil, err
	}
	dealt := []any{}
	for _, r := range done {
		if listed[r.i("id")] {
			continue // still on the list above, so not dealt with
		}
		outgoing := actor.IsPerson(r.str("requester"))
		other, text := r.str("requester"), r.str("body")
		if outgoing {
			other = r.str("target")
		}
		if verdict, has := shownVerdict(r); has && verdict != "" {
			text = verdict
		}
		dealt = append(dealt, map[string]any{"id": r.i("id"), "name": db.MsgNameOf(e.DB, r.str("ref")), "outgoing": outgoing, "agent": other, "state": r.str("state"),
			"line": textsafe.Cut(oneline(firstLine(text)), lineShown)})
	}
	out["dealt"] = dealt
	return out, nil
}
