package compose

import (
	"context"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/chatport"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/internal/chatterm"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/kit/paths"
)

// chatPort is the port of the agents whose session runs in Chat mode, built once; the tick runs its reader loop.
func (p *Parts) chatPort(tell peerDelivery) *chatport.Port {
	p.chatOnce.Do(func() {
		drv := claudecode.Driver{Host: agenthost.Host(p.home)}
		env := NewPeerEnv(p.home, p.db, p.panePid, tell, agent.DeliverEnv{}, p.log)
		p.chat = &chatport.Port{
			Chat: func(a string) agent.Chat {
				if !p.chatSession(a) {
					return nil
				}
				return drv
			},
			Socket:      func(a string) string { return paths.ChatSocket(p.home, a) },
			OnDelivered: env.OnDelivered,
			OnFailed:    env.OnFailed,
			Ask: func(ctx context.Context, a string, ask agent.Event) (agent.AskAnswer, bool) {
				pr := p.prompts.Load()
				if pr == nil {
					return agent.AskAnswer{}, false
				}
				answer, ok, err := pr.AskStream(ctx, a, ask.Request, ask.Tool, ask.Input)
				if err != nil && p.log != nil {
					p.log("  chat: %s: ask for %s: %v", a, ask.Tool, err)
				}
				return answer, ok
			},
			OnRead: func(a string) {
				if pr := p.prompts.Load(); pr != nil {
					pr.ReaderOpened(a)
				}
			},
			OnTurnEnd: func(a string, failed bool) {
				proposalwrites.TurnEnded(a)
				if p.log != nil {
					p.log("  chat: %s: turn ended (failed %v)", a, failed)
				}
			},
		}
	})
	p.chatBuilt.Store(p.chat)
	return p.chat
}

// SetPrompts gives the parts the daemon's prompt code.
func (p *Parts) SetPrompts(e *prompts.Env) {
	e.AtDialog = p.atDialog
	p.prompts.Store(e)
}

// ChatPort is the port that reads the Chat holders' streams, nil until the parts are bound.
func (p *Parts) ChatPort() *chatport.Port { return p.chatBuilt.Load() }

// chatSession is whether agent's session runs under a Chat holder now: its socket is there. The setting says how the next one runs.
func (p *Parts) chatSession(a string) bool { return chatterm.Running(p.home, a) }
