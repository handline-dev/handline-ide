package reads

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// seconds is a stamp to the fraction of a second: a column, or a number in an event's payload.
func seconds(v any) float64 {
	switch n := v.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	case json.Number:
		f, _ := n.Float64()
		return f
	}
	return 0
}

// taskTimeline is TaskDetail.timeline: the task's comments, handoffs (a request that carried one is that handoff's
// row), the other requests linked to it (not a comment's tell, the ask a comment to the founder opens or a return that told a comment, which repeat the comment), the edits of its brief, its marks done, the notes it was sent back with, the lessons added on it and the commands its agents asked the founder to run while doing it, oldest first to the
// fraction of a second. parts cuts a text at the images it names; a comment, a handoff, an edit and a reject row carry them. hide, for a
// person's view, leaves out the handoffs, turns and requests between an agent and its own temps; comments come already filtered. The
// request the task was made from (from) is its brief, not a row.
func (e *Env) taskTimeline(tid, from int64, comments, reqs []row, parts func(string) []any, hide tempTalk) ([]any, error) {
	type entry struct {
		at  float64
		row map[string]any
	}
	var out []entry
	add := func(at float64, who, kind, text string, comment, edited any, imaged bool) {
		text = textsafe.Text(text)
		r := map[string]any{"at": ts(at), "who": who, "kind": kind, "text": text, "comment": comment, "edited_at": edited}
		if imaged {
			if p := parts(text); p != nil {
				r["parts"] = p
			}
		}
		out = append(out, entry{at, r})
	}
	for _, m := range comments {
		var edited any
		if m.set("edited_at") {
			edited = ts(m["edited_at"])
		}
		add(seconds(m["created_at"]), m.str("author"), "comment", m.str("body"), m.i("id"), edited, true)
	}
	events, err := query(e.DB, "SELECT ts, agent, kind, payload FROM events WHERE kind IN ('task_handoff', 'edit_task', 'mark_task_done', 'discard_task', 'reopen_task', "+
		"'task_turn_push', 'task_turn_pop', 'task_forward', '"+db.LessonKind+"') AND "+eventTask+" = ? ORDER BY id", tid)
	if err != nil {
		return nil, err
	}
	// A request that forwards a comment or a turn's return is that comment's or turn's row, and one that carried a handoff the handoff's.
	// The task's brief (briefSQL) never delivered is its body, not a request: a draft's brief is born unsent.
	hidden, err := db.IDs(e.DB, "SELECT l.request_id FROM task_requests l JOIN tasks t ON t.id = l.task_id JOIN requests r ON r.id = l.request_id "+
		"WHERE l.task_id = ? AND (l.request_id IN ("+db.ForwardedSQL+") OR (r.kind = 'task' AND "+briefSQL+" AND NOT r."+reachedSQL+"))", tid)
	if err != nil {
		return nil, err
	}
	facts := readTimelineEventFacts(events, hidden)
	for _, r := range reqs {
		if r.i("id") == from || facts.carried[r.i("id")] || r.i("notice") == 2 || r.set("comment_id") { // a comment's tell, or the ask a comment to the founder opened, repeats the comment row
			continue
		}
		if r.str("requester") == db.NoticeRequester { // the board's own: a notice belongs to its chat, a delivery repeats the assign, handoff or turn row
			continue
		}
		if hide.between(r.str("requester"), r.str("target")) {
			continue
		}
		first := ""
		if lines := textsafe.SplitLines(strings.TrimSpace(r.str("body"))); len(lines) > 0 {
			first = lines[0]
		}
		add(seconds(r["ts"]), r.str("requester")+" → "+r.str("target"), "request", fmt.Sprintf("%s  %s", r.str("state"), first),
			nil, nil, false)
		if f, ok := facts.forwards[r.i("id")]; ok {
			out[len(out)-1].row["forwards"] = f
		}
	}
	for index, ev := range events {
		p := decodeObject(ev.str("payload"))
		at := seconds(ev["ts"])
		switch ev.str("kind") {
		case "task_handoff":
			if p["at"] != nil {
				at = seconds(p["at"])
			}
			if hide.between(text(p["from"]), text(p["to"])) {
				continue
			}
			note, _ := p["note"].(string)
			add(at, fmt.Sprintf("%v → %v", p["from"], p["to"]), "handoff", note, nil, nil, true)
		case "edit_task":
			if b, ok := p["body"].(map[string]any); ok {
				text, _ := b["new"].(string)
				add(at, ev.str("agent"), "edit", text, nil, nil, true)
			}
		case "mark_task_done", "discard_task":
			note := facts.pastNotes[index]
			from, to := text(p["from"]), "done"
			if ev.str("kind") == "discard_task" {
				to = "discarded"
			}
			if from == "" && note == "" {
				continue
			}
			const imaged = false
			add(at, ev.str("agent"), "state", from+" -> "+to, nil, nil, imaged)
			if note != "" {
				out[len(out)-1].row["note"] = textsafe.Text(note)
			}
		case "task_turn_push":
			if hide.between(ev.str("agent"), text(p["to"])) {
				continue
			}
			var comment any // the comment the turn was handed over with
			if m, _ := rpc.AsInt(p["comment"]); m != 0 {
				comment = m
			}
			add(at, fmt.Sprintf("%s → %s", ev.str("agent"), text(p["to"])), "turn", text(p["ask"]), comment, nil, false)
			out[len(out)-1].row["turn"] = "push"
		case "task_turn_pop":
			if to := text(p["to"]); to != "" && !hide.between(text(p["agent"]), to) { // a stack cleared by an end or a draft gives the task to no one; a note is a comment's row
				who := text(p["agent"])
				if by := ev.str("agent"); actor.IsPerson(who) && actor.IsPerson(by) { // any person may answer a person's turn
					who = by
				}
				const imaged = false
				add(at, fmt.Sprintf("%s → %s", who, to), "turn", "", nil, nil, imaged)
				out[len(out)-1].row["turn"] = "pop"
			}
		case db.LessonKind:
			add(at, ev.str("agent"), "lesson", text(p["text"]), nil, nil, false)
		}
	}
	for _, p := range e.taskRuns(tid) {
		command, _ := p.runCommand()
		add(float64(p.created), p.text("requested_by"), "run", command, nil, nil, false)
		out[len(out)-1].row["proposal"] = e.proposalView(p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at < out[j].at })
	rows := make([]any, len(out))
	for i, x := range out {
		rows[i] = x.row
	}
	return rows, nil
}

type timelineEventFacts struct {
	carried   map[int64]bool
	forwards  map[int64]string
	pastNotes map[int]string
}

// readTimelineEventFacts collects the request links and past results needed before the timeline rows can be drawn.
func readTimelineEventFacts(events []row, hidden []int64) timelineEventFacts {
	facts := timelineEventFacts{
		carried:   map[int64]bool{},
		forwards:  map[int64]string{},
		pastNotes: map[int]string{},
	}
	for _, rid := range hidden {
		facts.carried[rid] = true
	}
	// The current result has its own place on the task. Once reopened, keep its last wording at the event that ended the task.
	endIndex, endNote := -1, ""
	for index, ev := range events {
		p := decodeObject(ev.str("payload"))
		switch ev.str("kind") {
		case "task_handoff":
			facts.carried[int64(seconds(p["request_id"]))] = true
		case "task_forward":
			facts.forwards[int64(seconds(p["request_id"]))] = text(p["carries"])
		case "mark_task_done":
			endIndex, endNote = index, text(p["done"])
		case "discard_task":
			endIndex, endNote = index, text(p["reason"])
		case "edit_task":
			if change, ok := p["evidence"].(map[string]any); ok {
				endNote = text(change["new"])
			}
		case "reopen_task":
			if endIndex >= 0 && endNote != "" {
				facts.pastNotes[endIndex] = endNote
			}
			endIndex, endNote = -1, ""
		}
	}
	return facts
}
