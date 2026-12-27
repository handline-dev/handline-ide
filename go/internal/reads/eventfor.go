package reads

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/kit/actor"
)

// EventFor is an event as person reads it (stream Hub.Render): a task's or an agent's row with the fields that differ by person read for
// them, and an event with a prompt with the choices they can take. Any other event is nil, read as logged.
func (e *Env) EventFor(person string, ev *stream.Event) *stream.Event {
	shown := e.seatEventAsAgent(person, ev)
	in := ev
	if shown != nil {
		in = shown
	}
	var mine *stream.Event
	switch ev.Topic {
	case "tasks":
		mine = e.TaskEventFor(person, in)
	case "chat":
		mine = e.lineEventFor(person, in)
	case "agents":
		if ev.Agent != nil {
			mine = e.agentEventFor(person, in, *ev.Agent)
		}
	}
	if mine == nil {
		mine = e.promptEventFor(person, in)
	}
	if mine != nil {
		return mine
	}
	return shown
}

// agentEventFor is an agent.changed row with what the agent last said to person and how much of it they have not seen (founderFields)
// read for them of the row whose talk it is (name: the agent, or the seat of person's ev stands for). The owner keeps their logged
// fields, and a person whose fields cannot be read gets none rather than the owner's.
func (e *Env) agentEventFor(person string, ev *stream.Event, name string) *stream.Event {
	if ev.Type != "agent.changed" || ev.Agent == nil {
		return nil
	}
	view, ok := decoded(ev)
	if !ok {
		return nil
	}
	updatedServers := defaultServerPages(view)
	private := (view["needs_login"] != nil || view["needs_github"] != nil) && name == *ev.Agent && (person == "" || view["owner"] != person)
	if private {
		hideOwnerOnly(view)
	}
	if person == "" || person == e.person() {
		if private || updatedServers {
			return withData(ev, view)
		}
		return nil
	}
	view["last_to_founder"], view["founder_unread"], view["founder_seen"] = nil, 0, 0
	view["waits_on"] = nil
	if f, err := e.For(person).viewFields(); err == nil {
		view["founder_unread"], view["founder_seen"] = f.founderUnread[name], f.founderSeen[name]
		if m := f.lastToFounder[name]; m != nil {
			view["last_to_founder"] = maps.Clone(m)
		}
		if !working(view) {
			view["waits_on"] = f.waits[name].wire()
		}
		if stored, err := e.storedViews(); err == nil {
			if st := readerStatus(stored[name], f.later); st != nil {
				view["status"] = st
			}
		}
	}
	return withData(ev, view)
}

// readerStatus starts from the stored status, before the owner's Later filter was applied to the event.
func readerStatus(raw json.RawMessage, later map[int64]map[string]any) any {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var stored map[string]any
	if dec.Decode(&stored) != nil {
		return nil
	}
	hideLaterStatus(stored, later)
	return stored["status"]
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

// OthersFields is, for each agent, what every person but the one the reads are for reads as their own on its row (agentEventFor): its
// last word to them, how much of it they have not seen and how far they have seen it. The agents watcher compares it beside the row, so a
// change only another person reads still sends agent.changed. Only those fields are read, so the shared view cache keeps the owner's.
// An agent no other person has fields on is not in it.
func (e *Env) OthersFields() (map[string]string, error) {
	people, err := query(e.DB, "SELECT id FROM people WHERE removed_at IS NULL ORDER BY id")
	if err != nil {
		return nil, err
	}
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	ownerFields, err := e.For("").viewFields()
	if err != nil {
		return nil, err
	}
	out, me := map[string]string{}, e.person()
	for _, r := range people {
		p := actor.Key(actor.Person, r.i("id"))
		if p == me {
			continue
		}
		f, err := e.For(p).viewFields()
		if err != nil {
			return nil, err
		}
		agents := slices.Concat(slices.Collect(maps.Keys(f.lastToFounder)), slices.Collect(maps.Keys(f.founderUnread)),
			slices.Collect(maps.Keys(f.founderSeen)), slices.Collect(maps.Keys(f.waits)), slices.Collect(maps.Keys(stored)))
		slices.Sort(agents)
		for _, a := range slices.Compact(agents) {
			waits, err := json.Marshal([]any{f.waits[a].wire(), readerStatus(stored[a], f.later)})
			if err != nil {
				return nil, err
			}
			ownerWaits, err := json.Marshal([]any{ownerFields.waits[a].wire(), readerStatus(stored[a], ownerFields.later)})
			if err != nil {
				return nil, err
			}
			if f.lastToFounder[a] == nil && f.founderUnread[a] == 0 && f.founderSeen[a] == 0 && bytes.Equal(waits, ownerWaits) {
				continue
			}
			b, err := json.Marshal([]any{f.lastToFounder[a], f.founderUnread[a], f.founderSeen[a], json.RawMessage(waits)})
			if err != nil {
				return nil, err
			}
			out[a] += p + "=" + string(b) + ";"
		}
	}
	return out, nil
}
