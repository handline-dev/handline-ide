package compose

import (
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/internal/wsmove"
)

// wsHolder is the placer's hold on a workspace's agents (placement.Placer.Hold).
type wsHolder interface {
	Hold(ws, why string)
	Unhold(ws string)
}

// wsMover is what workspace.move and the sweep of its old folders run on, built at the first ask: nil without runners or a placer that
// holds a workspace.
func (p *Parts) wsMover(cfg Config) *wsmove.Mover {
	p.movers.Do(func() {
		reg := cfg.Nodes
		if reg == nil {
			return
		}
		h, ok := reg.Placer.(wsHolder)
		if !ok {
			return
		}
		p.mover = &wsmove.Mover{DB: p.db, Self: reg.Self, Here: here{reg}, Online: reg.Online, Hold: h.Hold, Unhold: h.Unhold,
			Machine: reg.Project, Now: cfg.Now, Log: cfg.Log,
			Sessions: func() (wsmove.Sessions, bool) {
				held, ok := p.HeldPorts()
				if !ok || p.LC == nil {
					return wsmove.Sessions{}, false
				}
				return wsmove.Sessions{Alive: held.Alive, Idle: held.Idle, Close: held.Close, LetGo: func(agent string) (bool, string) {
					ok, said, err := p.LC.Manager.LetGo(agent)
					if err != nil {
						return false, err.Error()
					}
					return ok, said
				}, Forget: func(agent string) {
					if err := p.LC.Manager.ForgetConversation(agent); err != nil {
						cfg.Log("wsmove: %s: its conversation was not let go: %v", agent, err)
					}
				}}, true
			}}
	})
	return p.mover
}

// moveWorkspace is workspace.move's port; nil when nothing can be moved.
func (p *Parts) moveWorkspace(cfg Config) func(ws, machine string) (string, error) {
	m := p.wsMover(cfg)
	if m == nil {
		return nil
	}
	return m.Move
}

// here is the master's own machine as a move reaches it.
type here struct{ reg *nodes.Registry }

func (h here) Project(op string, params map[string]any, _ time.Duration) (map[string]any, error) {
	return projectdir.Serve(op, params)
}

func (h here) Name() string { return h.reg.NodeName("") }
