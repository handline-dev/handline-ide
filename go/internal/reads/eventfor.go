package reads

import (
	"bytes"
	"encoding/json"
	"maps"

	"github.com/handline/handline/go/data/stream"
)

// EventFor is an event as person reads it (stream Hub.Render): a task's or an agent's row with the fields that differ by person read for
// them. Any other event is nil, read as logged.
func (e *Env) EventFor(person string, ev *stream.Event) *stream.Event {
	switch ev.Topic {
	case "tasks":
		return e.TaskEventFor(person, ev)
	case "agents":
		return e.agentEventFor(person, ev)
	}
	return nil
}

// agentEventFor is an agent.changed row with what the agent last said to person and how much of it they have not seen (founderFields)
// read for them; the owner reads it as logged, and a person whose fields cannot be read gets none rather than the owner's.
func (e *Env) agentEventFor(person string, ev *stream.Event) *stream.Event {
	if ev.Type != "agent.changed" || ev.Agent == nil || person == e.person() {
		return nil
	}
	view, ok := decoded(ev)
	if !ok {
		return nil
	}
	name := *ev.Agent
	view["last_to_founder"], view["founder_unread"], view["founder_seen"] = nil, 0, 0
	if f, err := e.For(person).viewFields(); err == nil {
		view["founder_unread"], view["founder_seen"] = f.founderUnread[name], f.founderSeen[name]
		if m := f.lastToFounder[name]; m != nil {
			view["last_to_founder"] = maps.Clone(m)
		}
	}
	return withData(ev, view)
}

// decoded is an event's data as a JSON object, its numbers kept as json.Number.
func decoded(ev *stream.Event) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(ev.Data))
	dec.UseNumber()
	var m map[string]any
	return m, dec.Decode(&m) == nil && m != nil
}

// withData is ev carrying data in place of its own; nil, read as logged, when data does not encode.
func withData(ev *stream.Event, data map[string]any) *stream.Event {
	b, err := json.Marshal(data)
	if err != nil {
		return nil
	}
	mine := *ev
	mine.Data = b
	return &mine
}
