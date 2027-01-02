package supervisor

import (
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
)

// The one send path to a session, for a person's message, another agent's and a task. Where each message is on its way is kept on its
// request (data/db/sending.go); what the port says of a write moves it here, and LandingSweep settles what no port settled.

// structuredAgent says whether the agent is delivered to by the send path.
func (e *Env) structuredAgent(agent string) bool {
	return e.Agents != nil && e.Agents.Structured(agent)
}

// openSession says whether the agent has a session a message can be told to: a structured agent's is its live process (it has no terminal
// to look for), a terminal agent's is its pane, which a closed one is woken in. state is the agent's row.
func (e *Env) openSession(agent string, state *db.AgentState) bool {
	if e.structuredAgent(agent) {
		return e.Agents.Live(agent)
	}
	pane, _ := state.Session()
	return pane != ""
}

// message is rows told to their agent in one write, with the notices folded into its text.
type message struct {
	rows, folded []*db.Request
	text         string
	mode         delivery.Delivery
	told         func(q db.Q) // what the board keeps of the telling, recorded with the write and taken back with it
}

// hand writes m to agent's session: sent, held behind a running turn, arrived, or waiting still, and then why.
func (e *Env) hand(q db.Q, agent string, m message) (db.SendState, string) {
	if !e.Agents.Live(agent) {
		return db.SendWaiting, addr.Ref(agent) + " has no live session"
	}
	op, sent := db.NextOp(m.rows...), false
	check(db.AtOnce(q, func(q db.Q) error { // recorded before the write: a crash after it must find it
		if sent = must(db.MarkSent(q, op, e.liveSession(q, agent), requestIDs(m.folded))); sent {
			m.told(q)
		}
		return nil
	}))
	if !sent {
		return db.SendWaiting, "withdrawn first"
	}
	receipt, err := e.Agents.Send(agent, op, forReader(q, agent, m.text), m.mode)
	if err != nil {
		check(db.MarkUnsent(q, op))
		return db.SendWaiting, err.Error()
	}
	switch receipt.State {
	case delivery.Queued:
		check(db.MarkHeld(q, op))
		return db.SendHeld, ""
	case delivery.Confirmed:
		check(e.SessionConfirmed(q, agent, op))
		return db.SendArrived, ""
	}
	return db.SendSent, ""
}

// sendWords writes words of the daemon's own to agent's session, for no request: nothing waits on them, and none is written twice.
func (e *Env) sendWords(q db.Q, agent, op, text string) (sent bool, why string) {
	if !e.Agents.Live(agent) {
		return false, addr.Ref(agent) + " has no live session"
	}
	if _, err := e.Agents.Send(agent, op, forReader(q, agent, text), delivery.Now); err != nil {
		return false, err.Error()
	}
	return true, ""
}

// The lines that head a message: one that came while its agent restarted, so the new session knows why it comes first, and one written
// before to a session whose record cannot be read. A blank line follows: the founder's words still end the prompt as typed.
const (
	arrivedDuringRestart = "(This arrived while you were restarting for a handoff.)\n\n"
	maybeReadBefore      = "(You may have this already: it was sent before, and whether it arrived could not be seen.)\n\n"
)

// headed is text under the line any of rows needs.
func headed(text string, rows ...*db.Request) string {
	lines := map[string]string{db.SendRestarting: arrivedDuringRestart, db.SendMaybe: maybeReadBefore}
	for _, r := range rows {
		if line := lines[r.SendNote.String]; line != "" {
			return line + text
		}
	}
	return text
}

// handingOff is why nothing more is typed at agent's session: from the moment a handoff is decided (its row, or the wait for its note)
// until the session is closed, what arrives goes to the session that follows. rows are the requests held back, each noted as such. ""
// when nothing is held.
func (e *Env) handingOff(q db.Q, agent string, rows ...*db.Request) string {
	held, err := db.RestartHeld(q, agent, e.now())
	check(err)
	if !held {
		return ""
	}
	for _, r := range rows {
		check(db.MarkCameRestarting(q, r.ID))
	}
	return "held while it restarts; the new session gets it"
}

// SessionConfirmed is what the session layer calls when the session shows op: the requests it told the agent about have landed.
func (e *Env) SessionConfirmed(q db.Q, agent, op string) (err error) {
	defer Catch(&err)
	for _, rid := range db.OpRequests(op) {
		e.landed(q, agent, rid)
	}
	return nil
}

// landed records that request rid was seen to arrive, unless another look said so first.
func (e *Env) landed(q db.Q, agent string, rid int64) {
	row := must(db.GetRequest(q, rid))
	if row == nil || row.State != "queued" {
		return
	}
	check(db.MarkLanded(q, rid))
	must(db.AddEvent(q, agent, "landed", db.KV{K: "request_id", V: rid}))
}

// SessionNotDelivered is what the session layer calls when op did not go through: written, it may have arrived, and LandingSweep looks
// for it in the session's record; not written, its requests wait again.
func (e *Env) SessionNotDelivered(op string, written bool) error {
	if written {
		return db.MarkUnsure(e.DB, op, "")
	}
	return db.MarkUnsent(e.DB, op)
}

// WriteHeld has write put op, which the port held, into the session: recorded first, so a restart knows it may be there. A nil error with
// write not called says the port is to drop the message: a request in it was closed since. The write itself holds no transaction.
func (e *Env) WriteHeld(agent, op string, write func() error) error {
	if len(db.OpRequests(op)) == 0 {
		return write()
	}
	if ok, err := db.MarkHeldSent(e.DB, op, e.liveSession(e.DB, agent)); err != nil || !ok {
		return err
	}
	err := write()
	if err != nil {
		if held := db.MarkHeld(e.DB, op); held != nil {
			e.log("  %s: recording that %s was not written failed: %v", agent, op, held)
		}
	}
	return err
}

// ResumeSends is the start of a daemon for agent. What a port held went with the last daemon, unwritten: it waits again, and a single say
// goes back to the port at once. What was written stays so: rewatch has the port look for its echo again, and LandingSweep does the rest.
func (e *Env) ResumeSends(q db.Q, agent string, rewatch func(op string)) (err error) {
	defer Catch(&err)
	for _, r := range must(db.OnTheWayTo(q, agent)) {
		if r.Sending != db.SendHeld {
			if rewatch != nil {
				rewatch(r.SendOp.String)
			}
			continue
		}
		check(db.MarkUnsent(q, r.SendOp.String))
		if r.Kind.String == sayKind && len(db.OpRequests(r.SendOp.String)) == 1 && e.structuredAgent(agent) {
			_, err := e.tellStructured(q, must(db.GetRequest(q, r.ID)), delivery.Queue)
			check(err)
		}
	}
	return nil
}

// tellStructured tells a structured agent about request row.
func (e *Env) tellStructured(q db.Q, row *db.Request, d delivery.Delivery) (what string, err error) {
	defer Catch(&err)
	agent, rid := row.Target, row.ID
	if !e.Agents.Live(agent) {
		return "queued - no live session; told when it is up", nil
	}
	if why := e.handingOff(q, agent, row); why != "" {
		return "queued - " + why, nil
	}
	folded := foldedNotices(q, agent)
	text := tellText(q, row, 1, nil, notParked, folded, e.imageLines(q, row), e.carried(q, row))
	if e.typedRow(q, row) {
		if why := e.typeable(agent); why != "" {
			defer e.sayInstead(q, rid)()
			e.log("  %s: request %d is said through the inbox, not typed: %s", agent, rid, why)
		} else {
			folded, text = nil, founderText(q, row, e.imageLines(q, row), e.carried(q, row))
		}
	}
	if e.Temps != nil && must(db.FounderAuthored(q, rid)) {
		if line := e.besideLine(q, agent, row); line != "" {
			text += "\n\n" + line
		}
	}
	state, why := e.hand(q, agent, message{rows: []*db.Request{row}, folded: folded, text: headed(text, row), mode: d, told: func(q db.Q) {
		check(db.MarkToldAhead(q, agent, rid, requestIDs(must(db.QueuedFor(q, agent))))) // becoming the head is not news
	}})
	switch state {
	case db.SendWaiting:
		return "queued - " + why, nil
	case db.SendHeld:
		return "held behind the running turn", nil
	}
	must(db.AddEvent(q, agent, "notified", db.KV{K: "request_id", V: rid}, db.KV{K: "more_waiting", V: 0}))
	e.log("  %s: told about request %d at once", agent, rid)
	return "sent", nil
}

// forReader is text as agent reads it: each <@key> written out as the name agent would use (addr.Render).
func forReader(q db.Q, agent, text string) string {
	r, err := addr.Of(q, agent, "")
	if err != nil {
		return text
	}
	return addr.Render(q, r, text)
}
