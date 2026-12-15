package reads

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/paths"
)

// Delivery is what the supervisor and the lifecycle know of an agent that the database does not hold. nil is none: a reason that
// needs it is then left out.
type Delivery interface {
	// WallReason is why typing at the agent would only spend quota, "" for none.
	WallReason(q db.Q, agent string, row *db.AgentState) (string, error)
	// ClosedWakeCause is what the next tick wakes a closed agent for, "" for nothing.
	ClosedWakeCause(agent string, row *db.AgentState) (string, error)
	// AccountFull is the agent's account and its short-window percent, when that is at the block.
	AccountFull(agent string) (acct string, pct int, full bool)
	// Wall is what holds back a wake that is due, nil when no wake is due or nothing holds it back.
	Wall(q db.Q, agent string, row *db.AgentState) (*Wall, error)
	// ForgottenResolve is the head request an agent looks to have forgotten (told, still open, nothing asked) and how long it has sat idle.
	ForgottenResolve(q db.Q, agent string, row *db.AgentState, now int64) (head, idleS int64, found bool, err error)
	// WakeWaitReason is the sentence for a wake that is due and walled, "" when no wake is due or nothing holds it back.
	WakeWaitReason(q db.Q, agent string, row *db.AgentState) (string, error)
	// FreshHeld is whether request rid, a task for agent, waits for the new session agent starts before it.
	FreshHeld(q db.Q, agent string, rid int64) (bool, error)
	// MidTurn is whether the agent's session is in a turn now.
	MidTurn(agent string) bool
	// HasBackgroundWork is whether the agent's session, its turn over, still runs background work.
	HasBackgroundWork(q db.Q, agent string) (bool, error)
	// Trigger is what the daemon's next tick would decide for the agent on account (hl triggers).
	Trigger(q db.Q, agent string, row *db.AgentState, account string) (Trigger, error)
}

// Trigger is the tick's verdict on an agent. When its triggers do not apply, Fired is false and Reason is the walled wake that holds it,
// "" for none.
type Trigger struct {
	Applies, Fired bool
	Kind, Reason   string
}

// QueueReason is why request rid, queued for agent, has not reached it. It is the one builder behind chat.messages'
// sending_reason and the chat detector's chat.message events.
//
// No reason names a terminal: a structured agent has none, and its closed session is one of the "closed, ..." reasons.
func (e *Env) QueueReason(agent string, rid int64) (string, error) {
	why, err := e.queueReasons([]queuedFor{{agent, rid}})
	return why[rid], err
}

// queuedFor is a request and the agent it is queued for.
type queuedFor struct {
	agent string
	rid   int64
}

// queueReasons is QueueReason of each request, by id: the requests are read together, and what holds an agent back once per agent.
func (e *Env) queueReasons(want []queuedFor) (map[int64]string, error) {
	out := map[int64]string{}
	if len(want) == 0 {
		return out, nil
	}
	ids := make([]int64, len(want))
	for i, w := range want {
		ids[i] = w.rid
	}
	rows, err := db.GetRequests(e.DB, ids)
	if err != nil {
		return nil, err
	}
	reqs := map[int64]*db.Request{}
	for _, r := range rows {
		reqs[r.ID] = r
	}
	var heads []db.QueuedHead
	for _, w := range want {
		if r := reqs[w.rid]; r != nil && !r.TellsNow() {
			heads = append(heads, db.QueuedHead{Agent: w.agent, Head: r})
		}
	}
	blocked, err := db.HeadsTaskBlocked(e.DB, heads)
	if err != nil {
		return nil, err
	}
	h := &agentHolds{e: e, hold: map[string]string{}, head: map[string]*db.Request{}}
	for _, w := range want {
		if out[w.rid], err = h.reason(w, reqs[w.rid], blocked[w.rid]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// agentHolds is what holds each agent's work back, and its effective queue head, each read once.
type agentHolds struct {
	e      *Env
	agents []string
	hold   map[string]string
	head   map[string]*db.Request
}

func (h *agentHolds) reason(w queuedFor, req *db.Request, blocked bool) (string, error) {
	if req != nil && req.TellsNow() {
		return h.state(w.agent, "sending now")
	}
	if blocked {
		return "its own task waits on another", nil
	}
	head, err := h.headOf(w.agent)
	if err != nil {
		return "", err
	}
	if head != nil && head.ID != w.rid {
		return "behind an earlier message", nil
	}
	return h.state(w.agent, "waiting for the agent")
}

func (h *agentHolds) headOf(agent string) (*db.Request, error) {
	if r, ok := h.head[agent]; ok {
		return r, nil
	}
	r, err := db.EffectiveHead(h.e.DB, agent)
	if err == nil {
		h.head[agent] = r
	}
	return r, err
}

// state is a short phrase for what holds agent's work back, or none when nothing does.
func (h *agentHolds) state(agent, none string) (string, error) {
	why, ok := h.hold[agent]
	if !ok {
		var err error
		if why, err = h.holdOf(agent); err != nil {
			return "", err
		}
		h.hold[agent] = why
	}
	if why == "" {
		return none, nil
	}
	return why, nil
}

// holdOf is what holds agent's work back, "" for nothing.
func (h *agentHolds) holdOf(agent string) (string, error) {
	e := h.e
	if h.agents == nil {
		h.agents = paths.ListAgents(e.Home)
	}
	if !contains(h.agents, agent) {
		return "not registered", nil
	}
	row, err := db.GetAgentState(e.DB, agent)
	if err != nil {
		return "", err
	}
	if row == nil {
		return "never started", nil
	}
	if row.State == states.Stalled {
		return "stalled", nil
	}
	if held, err := db.RestartHeld(e.DB, agent, db.Now()); err != nil {
		return "", err
	} else if held {
		return "held while it restarts; the new session gets it", nil
	}
	closed := row.ClosedAt.Valid && row.ClosedAt.Int64 != 0
	if closed {
		return h.closedState(agent, row)
	}
	if row.State == states.Handoff {
		return "mid-handoff", nil
	}
	if e.Delivery != nil && e.Delivery.MidTurn(agent) {
		return "mid-turn", nil
	}
	if e.Delivery != nil {
		why, err := e.Delivery.WallReason(e.DB, agent, row)
		if err != nil {
			return "", err
		}
		if why != "" {
			return "account at the wall", nil
		}
	}
	return "", nil
}

func (h *agentHolds) closedState(agent string, row *db.AgentState) (string, error) {
	if d := h.e.Delivery; d != nil {
		if _, _, full := d.AccountFull(agent); full {
			return "closed, account full", nil
		}
		cause, err := d.ClosedWakeCause(agent, row)
		if err != nil {
			return "", err
		}
		if cause != "" {
			return "closed, waking", nil
		}
	}
	head, err := h.headOf(agent)
	if err != nil {
		return "", err
	}
	if head != nil && head.DeliveredAt.Valid && head.DeliveredAt.Int64 != 0 {
		return "closed, holding", nil
	}
	return "closed, nothing to wake it", nil
}

func contains(xs []string, s string) bool {
	for _, x := range xs {
		if x == s {
			return true
		}
	}
	return false
}
