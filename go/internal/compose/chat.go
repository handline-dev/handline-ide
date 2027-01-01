package compose

import (
	"context"
	"errors"
	"maps"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/chatport"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/chatrelay"
	"github.com/handline/handline/go/internal/chatterm"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/paths"
)

// chatPort is the port of the agents whose session runs in Chat mode, built once; the tick runs its reader loop.
func (p *Parts) chatPort(tell peerDelivery) *chatport.Port {
	p.chatOnce.Do(func() {
		drv := claudecode.Driver{Host: agenthost.Host(p.home)}
		env := NewPeerEnv(p.home, p.db, p.panePid, nil, tell, agent.DeliverEnv{}, p.log)
		self := ""
		if p.nodes != nil {
			self = p.nodes.Self
		}
		p.chat = &chatport.Port{
			Chat: func(a string) agent.Chat {
				if !p.chatSession(a) {
					return nil
				}
				if p.LC != nil && p.LC.Launch != nil {
					if vendor, err := p.LC.Launch.Ports.Vendors.ForAgent(a); err == nil {
						return agent.ChatOf(vendor)
					}
				}
				return drv
			},
			Socket:      func(a string) string { return paths.ChatSocket(p.home, a) },
			LoadBinding: p.loadChatBinding,
			SaveBinding: p.saveChatBinding,
			Self:        self,
			Serves:      p.chatServes,
			OnDelivered: env.OnDelivered,
			OnFailed:    env.OnFailed,
			WriteHeld: func(a, op string, write func() error) error {
				if p.tell == nil {
					return errors.New("the delivery ledger is not available")
				}
				return p.tell.WriteHeld(a, op, write)
			},
			SettleFailed: func(a, op, why string, written bool) error {
				if durable, ok := tell.(interface {
					SessionNotDeliveredDurable(string, string, string, bool) error
				}); ok {
					return durable.SessionNotDeliveredDurable(a, op, why, written)
				}
				return errors.New("durable delivery settlement is not available")
			},
			SaveSession: func(a, session, start string) error {
				account, err := team.CurrentAccount(p.db, a)
				if err != nil {
					return err
				}
				return db.RecordChatSession(p.db, a, account, session, start)
			},
			OnRows: func(a, holder string, seq int64, rows []agent.Row) error {
				converted := make([]transcript.Row, len(rows))
				for i, row := range rows {
					if row.Kind == "tool_result" {
						if result, ok := row.Body["tool_result"].(map[string]any); ok {
							row.Body = maps.Clone(row.Body)
							result = maps.Clone(result)
							row.Body["tool_result"] = result
							if output, ok := result["text"].(string); ok {
								text, dropped := transcript.FitOutput(output, transcript.ResultMax)
								result["text"], result["truncated"], result["dropped_lines"] = text, dropped > 0, dropped
							}
						}
					}
					converted[i] = transcript.Row{Kind: row.Kind, Body: row.Body}
				}
				_, err := transcript.WriteFrom(p.db, a, holder, seq, time.Now().Unix(), converted)
				return err
			},
			OnUsage: func(a string, turn agent.Usage) error {
				account, err := team.CurrentAccount(p.db, a)
				if err != nil {
					return err
				}
				call := usage.Call{Session: turn.Session, Req: turn.Session + ":" + turn.Request, TS: turn.Started, Model: turn.Model, ReportedUSD: turn.ReportedUSD,
					Tokens: usage.Tokens{Inp: turn.Input, Out: turn.Output, CR: turn.CacheRead, CC: turn.CacheWrite, Thinking: turn.Thinking}}
				return (&usage.Env{Home: p.home}).SaveCalls(p.db, account, "", []usage.Call{call})
			},
			LogRows: func(a string, err error) {
				if p.log != nil {
					if err != nil {
						p.log("  chat: %s: row write failed: %v", a, err)
					} else {
						p.log("  chat: %s: row writes resumed", a)
					}
				}
			},
			LogSkipped: func(a, holder string, seq int64, err error) {
				if p.log != nil {
					p.log("  chat: %s: record %s/%d dropped, its write fails for good: %v", a, holder, seq, err)
				}
			},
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

func (p *Parts) loadChatBinding(a string) (string, error) {
	if p.db == nil {
		return "", nil
	}
	value, _, err := db.Meta(p.db, "chat-instance:"+a)
	return value, err
}

func (p *Parts) saveChatBinding(a, instance string) error {
	if p.db == nil {
		return errors.New("the board is not open")
	}
	if instance == "" {
		return db.ClearMeta(p.db, "chat-instance:"+a)
	}
	return db.SetMeta(p.db, "chat-instance:"+a, instance)
}

func (p *Parts) chatServes(a, node, instance string) (bool, error) {
	if p.nodes == nil {
		return false, errors.New("the runner cannot be asked about its holder")
	}
	name := ""
	if sessions, err := p.nodes.SessionsOn(node); err == nil {
		for opened, key := range sessions {
			if key == a {
				name = filepath.Base(paths.ChatSocket("", opened))
				break
			}
		}
	}
	return chatrelay.Serves(p.nodes, node, instance, name)
}

// chatAgents also watches saved bindings whose relay socket is absent while a runner is away.
func (p *Parts) chatAgents() []string {
	names := paths.ListAgents(p.home)
	if p.db == nil {
		return names
	}
	keys, err := db.MetaNames(p.db, "chat-instance:")
	if err != nil {
		return names
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		seen[name] = true
	}
	for _, key := range keys {
		name := strings.TrimPrefix(key, "chat-instance:")
		if name != "" && !seen[name] {
			names = append(names, name)
		}
	}
	return names
}

// chatSession is whether agent's session runs under a Chat holder now: its socket is there. The setting says how the next one runs.
func (p *Parts) chatSession(a string) bool { return chatterm.Running(p.home, a) }
