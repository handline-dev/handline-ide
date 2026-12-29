package reads

import (
	"sort"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/internal/transcript"
)

// What the chat topic's events carry is what the chat reads return, built by the same functions: these are the entry points the watcher
// calls with the ids it found changed.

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
	return e.replyItemOf(r, runs), agent, true, nil
}

// PromptItem is the prompt block with that id as a transcript item, and the agent it belongs to; ok is false when there is no such block.
func (e *Env) PromptItem(id int64) (item map[string]any, agent string, ok bool, err error) {
	b, err := queryOne(e.DB, "SELECT * FROM prompt_blocks WHERE id = ?", id)
	if err != nil || b == nil {
		return nil, "", false, err
	}
	return promptItemOf(b.str("agent"), b), b.str("agent"), true, nil
}

// SessionItem is a session start as a chat item and its agent; false for a start the chat does not mark, and until the session id is known.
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

// taskCardKinds are the kinds of event drawn as a task's card, and a batch discard's.
func taskCardKinds() []string {
	kinds := []string{batchKind}
	for k := range transcriptEvents {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	return kinds
}

// ownKinds are the events the agent's own chat shows of itself: an account move that landed, a person's that could not run, a new
// conversation on another tool, a seat of it hired for a task (concurrent work started) or let go once it is over (ended), and a macOS
// permission window its command raised that is no longer up, and a stop that asked for a person once it is over.
var ownKinds = []string{"moved_account", db.MoveFailedKind, team.ToolMovedKind, temps.HiredEvent, temps.LeftEvent, db.MacAskAnswered, "stop_ended"}

// ownItemOf is an ownKinds event as a transcript item: account_moved (cause manual for a person's move, policy for the daemon's; an
// event written before moves kept a reason reads one from its trigger), move_failed, tool_moved, concurrent_work or macos_answered; false
// for any other event.
func ownItemOf(ev row, label func(string) string) (map[string]any, bool) {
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
			reason = states.MovedWhy(text(p["trigger"]), label(text(p["from"])))
		}
		return map[string]any{"id": id, "at": at, "kind": "account_moved", "account_moved": map[string]any{"from": text(p["from"]),
			"to": text(p["to"]), "cause": cause, "note_written": written, "resumed": resumed, "reason": reason}}, true
	case team.ToolMovedKind:
		var by any
		if b := text(p["by"]); b != "" {
			by = b
		}
		return map[string]any{"id": id, "at": at, "kind": "tool_moved", "tool_moved": map[string]any{"from": team.ToolTitle(text(p["from"])),
			"to": team.ToolTitle(text(p["to"])), "by": by}}, true
	case db.MoveFailedKind:
		return map[string]any{"id": id, "at": at, "kind": "move_failed",
			"move_failed": map[string]any{"to": text(p["to"]), "reason": text(p["reason"])}}, true
	case temps.HiredEvent, temps.LeftEvent:
		work := map[string]any{"task_id": num(p["task_id"]), "seat": text(p["seat"]), "phase": "started"}
		if ev.str("kind") == temps.LeftEvent {
			work["phase"], work["ended"] = "ended", text(p["ended"])
		}
		return map[string]any{"id": id, "at": at, "kind": "concurrent_work", "concurrent_work": work}, true
	case "stop_ended":
		title := verdict.ParseStuckKind(text(p["kind"])).Title()
		if needed, _ := p["needed"].(bool); !needed || title == "" {
			return nil, false
		}
		var detail any
		if why := text(p["why"]); why != "" {
			detail = why
		}
		return map[string]any{"id": id, "at": at, "kind": "stopped", "stopped": map[string]any{"kind": text(p["kind"]), "title": title,
			"since": ts(num(p["since"])), "ended_at": at, "detail": detail}}, true
	case db.MacAskAnswered:
		return map[string]any{"id": id, "at": at, "kind": "macos_answered", "macos_answered": map[string]any{"name": text(p["name"]), "state": text(p["state"])}}, true
	}
	return nil, false
}
