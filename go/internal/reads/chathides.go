package reads

import (
	"bytes"
	"encoding/json"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// ChatEventHidden is whether person is kept from a chat event, as the chat reads keep them (stream Hub.Hides): a message that is another
// person's chat with an agent (requestref.OthersChat), and a transcript item of an agent whose session is not theirs
// (requestref.SessionRefusal). Every other event is not hidden.
func (e *Env) ChatEventHidden(person string, ev *stream.Event) bool {
	if ev.Topic != "chat" {
		return false
	}
	switch ev.Type {
	case "chat.transcript":
		return ev.Agent == nil || requestref.SessionRefusal(e.DB, person, *ev.Agent) != nil
	case "chat.message", "chat.message_removed":
		dec := json.NewDecoder(bytes.NewReader(ev.Data))
		dec.UseNumber()
		var m map[string]any
		if dec.Decode(&m) != nil {
			return true
		}
		id, ok := rpc.AsInt(m["id"])
		return !ok || requestref.OthersChat(e.DB, person, id)
	}
	return false
}
