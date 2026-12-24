package compose

import (
	"context"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"

	"github.com/handline/handline/go/internal/movestate"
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
		p.mover = &wsmove.Mover{DB: p.db, Self: reg.Self, Here: here{reg}, State: reg.State, VersionWhy: reg.VersionWhy, Hold: h.Hold, Unhold: h.Unhold,
			Machine: reg.Project, Board: movestate.Default, AgentWait: reg.WaitFor, Now: cfg.Now, Log: cfg.Log,
			Reclaim: func(node, why string, agents []string, pushed func(task int64) string) error {
				_, err := reg.ReclaimOf(node, why, agents, pushed)
				return err
			},
			Sessions: func() (wsmove.Sessions, bool) {
				held, ok := p.HeldPorts()
				if !ok || p.LC == nil {
					return wsmove.Sessions{}, false
				}
				return wsmove.Sessions{Alive: held.Alive, Idle: held.Idle, Close: held.Close, Blocker: p.moveBlocker, LetGo: func(agent string) (bool, string) {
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
	if op == "clone" {
		url, _ := params["url"].(string)
		path, _ := params["path"].(string)
		if err := projectdir.CheckURL(url); err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.Background(), projectdir.CloneLimit)
		defer cancel()
		if err := projectdir.Clone(ctx, url, path); err != nil {
			return nil, err
		}
		return map[string]any{"path": path}, nil
	}
	return projectdir.Serve(op, projectdir.WithMachine(params, h.Name()))
}

func (h here) Name() string { return h.reg.NodeName("") }

// originsEvery is how often, in seconds, the master reads what its own workspaces' folders are cloned from, as a runner's heartbeat
// says it of its own.
const originsEvery = 5 * 60

// keepOwnOrigins keeps what each folder of the workspaces on this machine (self) is cloned from and how many of its branches are only here.
func keepOwnOrigins(q db.Q, self string) error {
	folders, err := team.FoldersOn(q, self, team.MastersOwn)
	if err != nil || len(folders) == 0 {
		return err
	}
	if err := team.KeepOrigins(q, self, team.MastersOwn, projectdir.Origins(folders)); err != nil {
		return err
	}
	return team.KeepUnpushed(q, self, team.MastersOwn, projectdir.UnpushedOf(folders))
}

// cancelWorkspaceMove is workspace.move.cancel's port; nil when nothing can be moved.
func (p *Parts) cancelWorkspaceMove(cfg Config) func(ws string) error {
	m := p.wsMover(cfg)
	if m == nil {
		return nil
	}
	return m.Cancel
}

// moveBlocker is what holds a session that is not at its prompt, as a move's wait says it: a prompt waiting for a person's answer, its
// subagents or background work, else a turn.
func (p *Parts) moveBlocker(agent string) string {
	if n := p.needsYou()(agent); n != nil && n.Kind == "permission" {
		return "waiting for your OK on a permission prompt"
	} else if n != nil && n.Kind == "question" {
		return "waiting for your answer to its question"
	}
	if p.LC != nil {
		if why := p.LC.Env.SubagentWait(agent, time.Now().Unix()); why != "" {
			_, subagents, _ := strings.Cut(why, " waits for ")
			return "waiting for " + subagents
		}
	}
	return "in a turn"
}
