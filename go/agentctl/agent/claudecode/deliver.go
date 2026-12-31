package claudecode

import (
	"context"
	"errors"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/peerport"
)

// Deliver writes into the session's peer inbox (package peerport), and types the founder's own words into its terminal. A session on a
// runner has its inbox socket on that device, out of reach: every message is typed into its terminal and confirmed by its prompt hooks.
func (Driver) Deliver(env agent.DeliverEnv) agent.Port {
	return &runnerAwarePort{inbox: inboxPort(env), typed: codex.Driver{}.Deliver(env), where: env.Where}
}

// runnerAwarePort sends through the inbox for a session here and by typing for one on a runner.
type runnerAwarePort struct {
	inbox *peerport.Port
	typed agent.Port
	where func(agent string) (agent.Place, error)
}

func (p *runnerAwarePort) via(a string) agent.Port {
	if pl, err := p.where(a); err == nil && pl.Elsewhere() {
		return p.typed
	}
	return p.inbox
}

func (p *runnerAwarePort) Structured(a string) bool { return true }
func (p *runnerAwarePort) Live(a string) bool       { return p.via(a).Live(a) }
func (p *runnerAwarePort) Send(a, op, text string, mode delivery.Delivery) (delivery.Receipt, error) {
	return p.via(a).Send(a, op, text, mode)
}
func (p *runnerAwarePort) Withdraw(a, op string) (delivery.Receipt, bool, error) {
	return p.via(a).Withdraw(a, op)
}
func (p *runnerAwarePort) Promote(a, op string) (delivery.Receipt, error) {
	return p.via(a).Promote(a, op)
}

// Rewatch is the inbox's: a runner's session has no inbox, so an earlier daemon's message to it is not watched for.
func (p *runnerAwarePort) Rewatch(a, op string, written time.Time) bool {
	return p.inbox.Rewatch(a, op, written)
}

func inboxPort(env agent.DeliverEnv) *peerport.Port {
	p := &peerport.Port{
		Sender:      peerinbox.New(),
		Ctx:         context.Background(),
		OnDelivered: env.OnDelivered,
		OnFailed:    env.OnFailed,
		Typed:       env.Typed,
		Typeable:    env.Typeable,
		TypeIn:      env.TypeIn,
	}
	p.Find = func(a string) (peerinbox.Session, error) {
		pl, err := env.Where(a)
		if errors.Is(err, agent.ErrNoSession) {
			return peerinbox.Session{}, peerinbox.ErrNoSession
		}
		if err != nil {
			return peerinbox.Session{}, err
		}
		if pl.Elsewhere() { // the inbox is a socket on the device the session runs on
			return peerinbox.Session{}, peerinbox.ErrNoSession
		}
		return peerinbox.ByCwd(pl.Config, pl.Cwd, pl.Alive)
	}
	if env.From != nil {
		p.From = func(a, op string) peerinbox.From { return peerinbox.From{Name: env.From(a, op)} }
	}
	return p
}
