package reads

import (
	"context"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// EventHidden is whether person is kept from an event, as the chat and inbox reads keep them (stream Hub.Hides): a chat message that is
// another person's chat with an agent (requestref.OthersChat), a transcript item of an agent whose session is not theirs
// (requestref.SessionRefusal), a chat line that is either, and an inbox item of a request to another person or of another person's chat with an agent. Every other
// event is not hidden.
func (e *Env) EventHidden(person string, ev *stream.Event) bool {
	switch {
	case ev.Topic == "chat" && ev.Type == "chat.transcript":
		return ev.Agent == nil || requestref.SessionRefusal(e.DB, person, *ev.Agent) != nil
	case ev.Topic == "chat" && (ev.Type == "chat.message" || ev.Type == "chat.message_removed"):
		id, ok := eventID(ev)
		return !ok || requestref.OthersChat(e.DB, person, id)
	case ev.Topic == "chat" && (ev.Type == "chat.line" || ev.Type == "chat.line_removed"):
		return e.lineHidden(person, ev)
	case ev.Topic == "agents" && ev.Agent != nil:
		return e.seatRowHidden(person, *ev.Agent)
	case ev.Topic == "inbox":
		id, ok := eventID(ev)
		return !ok || e.othersInboxItem(person, id)
	}
	return false
}

// lineHidden is whether person is kept from a chat.line or chat.line_removed event, as chat.page keeps the line from them: a person's page is
// of their own seat of the agent (viewSeat), and lists no message of another person's chat with it.
func (e *Env) lineHidden(person string, ev *stream.Event) bool {
	m, ok := decoded(ev)
	if !ok || ev.Agent == nil || requestref.SessionRefusal(e.DB, person, *ev.Agent) != nil {
		return true
	}
	said, ok := m["message"]
	if !ok {
		return false
	}
	if line, ok := said.(map[string]any); ok {
		said = line["id"]
	}
	id, ok := rpc.AsInt(said)
	return !ok || requestref.OthersChat(e.DB, person, id)
}

// eventID is the id field of an event's data.
func eventID(ev *stream.Event) (int64, bool) {
	m, ok := decoded(ev)
	if !ok {
		return 0, false
	}
	return rpc.AsInt(m["id"])
}

// othersInboxItem is whether request id is in another person's inbox (sent to them) or is another person's chat with an agent. A failed
// read counts as one.
func (e *Env) othersInboxItem(person string, id int64) bool {
	var target string
	var other bool
	err := e.DB.QueryRowContext(context.Background(), "SELECT target, "+requestref.OthersChatSQL+" FROM requests WHERE id = ?", person, id).Scan(&target, &other)
	return err != nil || other || (actor.IsPerson(target) && target != person)
}
