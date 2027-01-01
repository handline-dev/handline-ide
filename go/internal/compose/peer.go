package compose

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/peerport"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// SettlePeerSends is the start of a daemon, run once the Env has its ports (telling a sender can start an agent): what the last daemon
// wrote to a terminal agent and had not seen is watched for again when the agent's session outlived it (Env.ResumeSends), and is unknown
// otherwise.
func (p *Parts) SettlePeerSends(agents supervisor.Agents) {
	if p.db == nil || p.tell == nil {
		return
	}
	r, _ := agents.(rewatcher)
	for _, agent := range p.chatAgents() {
		var rewatch func(op string, written time.Time) bool
		if r != nil {
			rewatch = func(op string, written time.Time) bool { return r.Rewatch(agent, op, written) }
		}
		if err := p.tell.ResumeSends(p.db, agent, rewatch); err != nil && p.log != nil {
			p.log("  %s: settling the messages the last daemon left: %v", agent, err)
		}
	}
}

var _ rewatcher = vendorAgents{}
var _ rewatcher = mixedAgents{}
var _ rewatcher = (*peerport.Port)(nil)

// rewatcher is the part of a port that goes on watching for a message an earlier daemon wrote (peerport.Port.Rewatch).
type rewatcher interface {
	Rewatch(agent, op string, written time.Time) bool
}

// peerDelivery is the Telling the peer port reports to.
type peerDelivery interface {
	SessionConfirmed(q db.Q, agent, op string) error
	SessionNotDelivered(agent, op, why string, written bool) error
}

// NewPeerPort is the Agents port of the terminal agents that peer reports through, as ag delivers: the session is the live one in the
// agent's worktree under its account and in its own pane (panePid), a message is delivered once its transcript shows it, and the outcome
// goes to tell. typed is how the founder's own words are typed at the terminal.
func NewPeerPort(ag agent.Agent, home string, d *sql.DB, panePid func(handle string) int, drawn func(handle string) bool, tell peerDelivery,
	typed agent.DeliverEnv, log func(string, ...any)) agent.Port {
	return ag.Deliver(NewPeerEnv(home, d, panePid, drawn, tell, typed, log))
}

// NewPeerEnv is what NewPeerPort gives the vendor's port: where the session is, who wrote a message, and where its outcome goes.
func NewPeerEnv(home string, d *sql.DB, panePid func(handle string) int, drawn func(handle string) bool, tell peerDelivery,
	typed agent.DeliverEnv, log func(string, ...any)) agent.DeliverEnv {
	env := typed
	env.Where = func(a string) (agent.Place, error) { return agentPlace(home, d, a, panePid, drawn) }
	env.From = func(a, op string) string { return peerFrom(d)(a, op).Name }
	env.OnDelivered = func(a, op string) {
		if err := inTx(d, func(q db.Q) error { return tell.SessionConfirmed(q, a, op) }); err != nil && log != nil {
			log("  %s: telling the delivery of %s failed: %v", a, op, err)
		}
	}
	env.OnFailed = func(a, op, why string, written bool) {
		if log != nil {
			log("  %s: %s not delivered: %s", a, op, why)
		}
		if err := tell.SessionNotDelivered(a, op, why, written); err != nil && log != nil {
			log("  %s: telling that %s was not delivered failed: %v", a, op, err)
		}
	}
	return env
}

// inTx runs fn in a transaction: the ledger move, the event and the sender's note of one outcome are one write.
func inTx(d *sql.DB, fn func(q db.Q) error) error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func findSession(home string, d *sql.DB, a string, panePid func(handle string) int) (peerinbox.Session, error) {
	pl, err := agentPlace(home, d, a, panePid, nil) // the inbox is a socket on this machine's disk: a runner's session has none here
	if err != nil {
		if errors.Is(err, agent.ErrNoSession) {
			return peerinbox.Session{}, peerinbox.ErrNoSession
		}
		return peerinbox.Session{}, err
	}
	return peerinbox.ByCwd(pl.Config, pl.Cwd, pl.Alive)
}

// agentPlace is where the live session of an agent runs, found through its row's account and worktree. Agents can share a worktree and an
// account, so a session counts only when its process runs in the agent's own pane, and an agent with no terminal has none. When the
// host cannot name the pane's process, or the process table cannot be read, the worktree alone decides. A session on a runner has its
// folder and files on that device, so it is asked of its terminal (drawn, nil for none) and read through its hooks' record here.
func agentPlace(home string, q *sql.DB, a string, panePid func(handle string) int, drawn func(handle string) bool) (agent.Place, error) {
	if q == nil { // the daemon's database is not open yet
		return agent.Place{}, agent.ErrNoSession
	}
	st, err := db.GetAgentState(q, a)
	if err != nil {
		return agent.Place{}, err
	}
	if st != nil {
		if _, _, onRunner := term.OnRunner(st.Terminal.String); onRunner {
			if drawn == nil || !drawn(st.Terminal.String) {
				return agent.Place{}, agent.ErrNoSession
			}
			return agent.Place{Hooks: &agent.PromptHooks{
				Mark: func() (int64, error) { return db.LastPromptEvent(q, a) },
				After: func(mark int64) ([]agent.Prompt, error) {
					prompts, err := db.PromptsAfter(q, a, mark)
					out := make([]agent.Prompt, len(prompts))
					for i, p := range prompts {
						out[i] = agent.Prompt{ID: p.ID, Length: p.Length}
					}
					return out, err
				},
			}}, nil
		}
	}
	cwd := ""
	if st != nil {
		cwd = worktreepaths.WorktreePath(st.Worktree.String) // the column may hold `<repo>::<path>`
	}
	if cwd == "" || st.Account.String == "" || st.Terminal.String == "" {
		return agent.Place{}, agent.ErrNoSession
	}
	config, err := team.AccountConfigDir(home, st.Account.String)
	if err != nil {
		return agent.Place{}, errors.New("no config directory for the agent's account")
	}
	alive := lock.Alive
	if root := panePid(st.Terminal.String); root > 0 {
		if mine := within(root); mine != nil {
			alive = func(pid int) bool { return lock.Alive(pid) && mine(pid) }
		}
	}
	return agent.Place{Config: config, Cwd: cwd, Alive: alive}, nil
}

// mixedAgents is supervisor.Agents for Chat-mode agents and peer-inbox agents: each call goes to the one the agent is delivered through.
type mixedAgents struct {
	peer supervisor.Agents
	// chat is the port of an agent whose session runs in Chat mode (isChat), before any other.
	chat   supervisor.Agents
	isChat func(agent string) bool
}

var _ supervisor.Agents = mixedAgents{}

func (m mixedAgents) of(agent string) supervisor.Agents {
	if binding, ok := m.chat.(interface{ HasBinding(string) bool }); ok && binding.HasBinding(agent) {
		return m.chat
	}
	if m.isChat != nil && m.isChat(agent) {
		return m.chat
	}
	return m.peer
}

func (m mixedAgents) Structured(agent string) bool { return m.of(agent).Structured(agent) }
func (m mixedAgents) Live(agent string) bool       { return m.of(agent).Live(agent) }
func (m mixedAgents) Send(agent, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	return m.of(agent).Send(agent, op, text, d)
}
func (m mixedAgents) Withdraw(agent, op string) (delivery.Receipt, bool, error) {
	return m.of(agent).Withdraw(agent, op)
}
func (m mixedAgents) Promote(agent, op string) (delivery.Receipt, error) {
	return m.of(agent).Promote(agent, op)
}
func (m mixedAgents) Rewatch(agent, op string, written time.Time) bool {
	return rewatch(m.of(agent), agent, op, written)
}

// vendorAgents is supervisor.Agents by the agent's vendor: the vendor's own port when it has one, else Claude Code's.
type vendorAgents struct {
	claude   supervisor.Agents
	others   map[string]supervisor.Agents
	vendorOf func(agent string) string
}

var _ supervisor.Agents = vendorAgents{}

func (v vendorAgents) of(agent string) supervisor.Agents {
	if port, ok := v.others[v.vendorOf(agent)]; ok {
		return port
	}
	return v.claude
}

func (v vendorAgents) Structured(agent string) bool { return v.of(agent).Structured(agent) }
func (v vendorAgents) Live(agent string) bool       { return v.of(agent).Live(agent) }
func (v vendorAgents) Send(agent, op, text string, d delivery.Delivery) (delivery.Receipt, error) {
	return v.of(agent).Send(agent, op, text, d)
}
func (v vendorAgents) Withdraw(agent, op string) (delivery.Receipt, bool, error) {
	return v.of(agent).Withdraw(agent, op)
}
func (v vendorAgents) Promote(agent, op string) (delivery.Receipt, error) {
	return v.of(agent).Promote(agent, op)
}
func (v vendorAgents) Rewatch(agent, op string, written time.Time) bool {
	return rewatch(v.of(agent), agent, op, written)
}

// rewatch is port's Rewatch, false for a port that cannot watch.
func rewatch(port supervisor.Agents, agent, op string, written time.Time) bool {
	r, ok := port.(rewatcher)
	return ok && r.Rewatch(agent, op, written)
}

// peerFrom is who the message op to a session is from: whoever wrote it (the agents named in the operation, "human" for the person), else
// the daemon. A message always says it is another's, never reads as the person's own typing.
func peerFrom(d *sql.DB) func(agent, op string) peerinbox.From {
	return func(agent, op string) peerinbox.From {
		authors, known := supervisor.AuthorsOfOp(d, op)
		if !known {
			return peerinbox.From{}
		}
		var names []string
		for _, a := range authors {
			if actor.IsPerson(a) {
				a = "human"
			}
			if a != agent && !slices.Contains(names, a) {
				names = append(names, a)
			}
		}
		return peerinbox.From{Name: strings.Join(names, ", ")}
	}
}

// runnerSessionDrawn is whether a session runs at a runner's terminal, as that terminal's hooks and screen say; a screen that cannot be
// read is not a yes.
func (p *Parts) runnerSessionDrawn(handle string) bool {
	if p.LC == nil || p.LC.term == nil {
		return false
	}
	session, known := p.LC.term.SessionOnScreen(handle)
	return session && known
}
