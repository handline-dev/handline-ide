package reads

import (
	"maps"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// A person's seat of an agent (team.SeatFor) is listed under the agent's name to that person alone: their agents.list row and agent.get of
// the agent are the seat's, and no one lists the seat itself.

// personSeat is whether key is a person's seat in ids: a seat whose owner is not its agent's owner.
func personSeat(ids map[string]Ident, key string) bool {
	it := ids[key]
	return it.HiredFrom != "" && it.Owner != ids[it.HiredFrom].Owner
}

// seatShown is the row whose view stands for agent in what person reads: person's seat of agent, else agent itself.
func seatShown(ids map[string]Ident, agent, person string) string {
	if person == "" || ids[agent].Owner == person {
		return agent
	}
	for k, it := range ids {
		if it.HiredFrom == agent && it.Owner == person && personSeat(ids, k) {
			return k
		}
	}
	return agent
}

// seatViewAs is the view of seat, shown as agent: agent's identity on the seat's state, chat and tokens.
func seatViewAs(view map[string]any, agent string, ids map[string]Ident) map[string]any {
	out := maps.Clone(view)
	delete(out, "hired_from")
	delete(out, "hired_for")
	WithIdent(out, agent, ids)
	return out
}

// viewer is the person the caller of c reads as, "" for an agent or the daemon.
func viewer(c *rpc.Conn) string {
	if c != nil && actor.IsPerson(c.Caller.Actor()) {
		return c.Caller.Actor()
	}
	return ""
}

// ShownAs is the agent whose name person sees agent under (stream Hub.Shown): the agent their own seat is of, else agent itself.
func (e *Env) ShownAs(person, agent string) string {
	if of, who, err := paths.PersonSeat(e.DB, agent); err == nil && who == person && of != "" {
		return of
	}
	return agent
}

// seatEventAsAgent is ev, an event of person's own seat, as the agent's (ShownAs): its Agent the agent's key and an agents row with the
// agent's identity; nil for any other event.
func (e *Env) seatEventAsAgent(person string, ev *stream.Event) *stream.Event {
	if ev.Agent == nil {
		return nil
	}
	agent := e.ShownAs(person, *ev.Agent)
	if agent == *ev.Agent {
		return nil
	}
	out := *ev
	out.Agent = &agent
	if ev.Topic != "agents" {
		return &out
	}
	view, ok := decoded(ev)
	ids, err := Idents(e.DB)
	if !ok || err != nil {
		return &out
	}
	return withData(&out, seatViewAs(view, agent, ids))
}

// seatRowHidden is whether person is kept from an agents row event of agent: another person's seat, or an agent person reads through a
// seat of their own, whose row would take the seat's place. A failed read hides it.
func (e *Env) seatRowHidden(person, agent string) bool {
	_, who, err := paths.PersonSeat(e.DB, agent)
	if err != nil || who != "" && who != person {
		return true
	}
	if who != "" {
		return false
	}
	_, seat, err := team.FindSeat(e.DB, agent, person)
	return err != nil || seat != "" && seat != agent
}

// noSeat is the key of no agent: what a person reads of an agent they have no seat of yet, which lists nothing.
var noSeat = actor.Key(actor.Agent, 0)

// viewSeat is the seat of agent whose chat and session the caller of c reads: a person's own seat of it (requestref.ViewSeat), noSeat while
// they have none; the agent itself for its owner and for the daemon.
func (e *Env) viewSeat(c *rpc.Conn, agent string) (string, error) {
	seat, err := requestref.ViewSeat(e.DB, requestref.Viewer(c), agent)
	if seat == "" {
		return noSeat, err
	}
	return seat, err
}
