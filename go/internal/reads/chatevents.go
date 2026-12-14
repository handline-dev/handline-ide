package reads

import (
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/internal/transcript"
)

// What the chat topic's events carry is what the chat reads return, built by the same functions: these are the entry points the watcher
// calls with the ids it found changed.

// ChatRequest is one request as chat.messages shows it.
type ChatRequest struct {
	Message           map[string]any
	ID                int64
	Requester, Target string
}

// ChatRequests reads requests for one pass of the chat watcher: the task board a task delivery's state needs is loaded once for the
// pass, not once a request.
type ChatRequests struct{ ch *chat }

// ChatRequests starts a pass; one that outlives a change of the board shows the board as it was.
func (e *Env) ChatRequests() *ChatRequests { return &ChatRequests{&chat{e: e, pass: true}} }

// Get is ChatRequest within the pass.
func (p *ChatRequests) Get(id int64) (*ChatRequest, error) {
	ch := p.ch
	r, err := ch.requestRow(id)
	if err != nil || r == nil {
		return nil, err
	}
	ms, err := ch.messagesOf([]row{r})
	if err != nil {
		return nil, err
	}
	return &ChatRequest{Message: ms[0].(map[string]any), ID: id, Requester: r.str("requester"), Target: r.str("target")}, nil
}

// TaskEventItem is the task event with that id as a transcript item, and the agent acting on the task it names, as chat.transcript gives
// it; ok is false when the chat does not show the event or its task is gone.
func (e *Env) TaskEventItem(id int64) (item map[string]any, agent string, ok bool, err error) {
	ev, err := queryOne(e.DB, "SELECT id, ts, agent, kind, payload, "+commentBodySQL+" FROM events WHERE id = ?", id)
	if err != nil || ev == nil {
		return nil, "", false, err
	}
	if item, agent, ok := commentCardOf(ev); ok {
		return item, agent, true, nil
	}
	if item, ok := ownItemOf(ev); ok {
		return item, ev.str("agent"), true, nil
	}
	item, tid, shown := taskItemOf(ev)
	if !shown {
		return nil, "", false, nil
	}
	if tid == 0 { // a batch: its author's chat
		return item, ev.str("agent"), true, nil
	}
	t, err := queryOne(e.DB, "SELECT "+db.ActingSQL("tasks")+" AS acting FROM tasks WHERE id = ?", tid)
	if err != nil || t == nil || inBatchCard(ev, t.str("acting")) {
		return nil, "", false, err
	}
	return item, t.str("acting"), true, nil
}

// ReplyItem is reply item id as a transcript item with its runs, and the agent it is of; ok is false when there is no such reply.
func (e *Env) ReplyItem(id int64) (item map[string]any, agent string, ok bool, err error) {
	r, agent, ok, err := transcript.ReplyByID(e.DB, id)
	if err != nil || !ok {
		return nil, "", false, err
	}
	runs, err := cmdruns.OfReply(e.DB, id)
	if err != nil {
		return nil, "", false, err
	}
	return replyItemOf(r, runs), agent, true, nil
}

// PromptItem is the prompt block with that id as a transcript item, and the agent it belongs to; ok is false when there is no such block.
func (e *Env) PromptItem(id int64) (item map[string]any, agent string, ok bool, err error) {
	b, err := queryOne(e.DB, "SELECT * FROM prompt_blocks WHERE id = ?", id)
	if err != nil || b == nil {
		return nil, "", false, err
	}
	return promptItemOf(b.str("agent"), b), b.str("agent"), true, nil
}

// SessionItem is a session start as a chat.transcript item and its agent; false for a start the chat does not mark, and until the session id is known.
func (e *Env) SessionItem(id int64) (item map[string]any, agent string, ok bool, err error) {
	starts, err := chatStarts(e.DB, "id = ?", id)
	if err != nil || len(starts) == 0 {
		return nil, "", false, err
	}
	item, ok = sessionItemOf(starts[0])
	return item, starts[0].str("agent"), ok, nil
}

// WorkingOf is a stored agent view (the agent_view row's JSON) as the spec's Working.
func WorkingOf(view string) map[string]any { return workingFrom(decodeObject(view)) }

// HasBackground is whether a stored agent view lists work running behind the agent's prompt (AgentView.background).
func HasBackground(view string) bool {
	jobs, _ := decodeObject(view)["background"].([]any)
	return len(jobs) > 0
}

// ChatTaskKinds are the kinds of event the chat shows: the task events, a batch discard's, a task_comment item's and ownKinds, sorted.
func ChatTaskKinds() []string {
	kinds := append(append(taskCardKinds(), commentCardKinds...), ownKinds...)
	sort.Strings(kinds)
	return kinds
}

// taskCardKinds are the kinds of event shown in the chat of the agent acting on the task, and a batch discard's.
func taskCardKinds() []string {
	kinds := []string{batchKind}
	for k := range transcriptEvents {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	return kinds
}

// ownKinds are the events the agent's own chat shows of itself: an account move that landed, a person's that could not run, a new
// conversation on another tool, and a seat of it hired for a task (concurrent work started) or let go once it is over (ended).
var ownKinds = []string{"moved_account", db.MoveFailedKind, team.ToolMovedKind, temps.HiredEvent, temps.LeftEvent}

// ownItemOf is an ownKinds event as a transcript item: account_moved (cause manual for a person's move, policy for the daemon's; an
// event written before moves kept a reason reads one from its trigger), move_failed, tool_moved, or concurrent_work; false for any other event.
func ownItemOf(ev row) (map[string]any, bool) {
	p := decodeObject(ev.str("payload"))
	id, at := itemID(ev.i("ts"), itemTask, ev.i("id")), ts(ev["ts"])
	switch ev.str("kind") {
	case "moved_account":
		cause := "policy"
		if text(p["trigger"]) == "forced" {
			cause = "manual"
		}
		written, _ := p["note_written"].(bool)
		resumed, _ := p["resumed"].(bool)
		reason := text(p["reason"])
		if reason == "" {
			reason = states.MovedWhy(text(p["trigger"]), text(p["from"]))
		}
		return map[string]any{"id": id, "at": at, "kind": "account_moved", "account_moved": map[string]any{"from": text(p["from"]),
			"to": text(p["to"]), "cause": cause, "note_written": written, "resumed": resumed, "reason": reason}}, true
	case team.ToolMovedKind:
		var by any
		if b := text(p["by"]); b != "" {
			by = b
		}
		atLimit, _ := p["at_limit"].(bool)
		return map[string]any{"id": id, "at": at, "kind": "tool_moved", "tool_moved": map[string]any{"from": team.ToolTitle(text(p["from"])),
			"to": team.ToolTitle(text(p["to"])), "by": by, "at_limit": atLimit}}, true
	case db.MoveFailedKind:
		return map[string]any{"id": id, "at": at, "kind": "move_failed",
			"move_failed": map[string]any{"to": text(p["to"]), "reason": text(p["reason"])}}, true
	case temps.HiredEvent, temps.LeftEvent:
		work := map[string]any{"task_id": num(p["task_id"]), "seat": text(p["seat"]), "phase": "started"}
		if ev.str("kind") == temps.LeftEvent {
			work["phase"], work["ended"] = "ended", text(p["ended"])
		}
		return map[string]any{"id": id, "at": at, "kind": "concurrent_work", "concurrent_work": work}, true
	}
	return nil, false
}
