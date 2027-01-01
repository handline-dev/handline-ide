package compose

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"

	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/internal/workcopy"
	"github.com/handline/handline/go/internal/wsmove"
	"github.com/handline/handline/go/protocol/rpc"
)

// wsHolder is the placer's hold on a workspace's agents (placement.Placer.Hold).
type wsHolder interface {
	Hold(ws, why string)
	HoldWorkspace(ws, why string) bool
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
		p.mover = &wsmove.Mover{DB: p.db, Self: reg.Self, Here: here{reg}, State: reg.State, VersionWhy: reg.VersionWhy, Hold: h.Hold, TryHold: h.HoldWorkspace, Unhold: h.Unhold,
			Machine: reg.Project, Board: movestate.Default, AgentWait: reg.WaitFor, Now: cfg.Now, Log: cfg.Log,
			PreserveCopies: func(folders []string) error { return workcopy.PreserveFolders(p.db, cfg.Home, folders, cfg.Log) },
			Reclaim: func(node, why string, agents []string, pushed func(task int64) string) error {
				_, err := reg.ReclaimOf(node, why, agents, pushed)
				return err
			},
			Sessions: func() (wsmove.Sessions, bool) {
				held, ok := p.HeldPorts()
				if !ok || p.LC == nil {
					return wsmove.Sessions{}, false
				}
				return wsmove.Sessions{Alive: held.Alive, Idle: func(agent string) bool { return held.Idle(agent) && p.safeToEndForMove(agent) }, Close: held.Close, Blocker: p.moveBlocker, Wake: held.Start,
					Note: func(agent string) bool {
						hold, _ := p.LC.Handoff.Hold(agent, "move", time.Now().Unix())
						return hold
					}, LetGo: func(agent string) (bool, string) {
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

// startMove is workspace.move's port; nil when nothing can be moved.
func (p *Parts) startMove(cfg Config) func(ws, machine, requestID string) (map[string]any, func() (string, error), error) {
	m := p.wsMover(cfg)
	if m == nil {
		return nil
	}
	return func(ws, machine, requestID string) (map[string]any, func() (string, error), error) {
		row, ended, err := m.Start(ws, machine, requestID)
		if row.ID == 0 {
			return nil, nil, err
		}
		var end func() (string, error)
		if ended != nil {
			end = func() (string, error) { done := <-ended; return done.Said, done.Err }
		}
		return row.Listed(), end, err
	}
}

// dismissAction is action.dismiss's port: a finished action is hidden from the screen that shows its subject.
func (p *Parts) dismissAction(cfg Config) func(id int64) error {
	return func(id int64) error {
		row, err := actions.Get(p.db, id)
		if errors.Is(err, sql.ErrNoRows) {
			nf := rpc.NotFoundError("no action " + strconv.FormatInt(id, 10))
			nf.Data = map[string]any{"what": "action", "name": strconv.FormatInt(id, 10)}
			return nf
		}
		if err != nil {
			return err
		}
		if row.State == actions.Running {
			return rpc.Refused("The action is still running: it can be hidden once it has ended.", "state", "")
		}
		now := time.Now
		if cfg.Now != nil {
			now = cfg.Now
		}
		return actions.Dismiss(p.db, id, now().Unix())
	}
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

// origins is the sweep that keeps this machine's origins; it does nothing without runners.
func (p *Parts) origins(cfg Config) func(q db.Q, now int64) error {
	if cfg.Nodes == nil {
		return func(db.Q, int64) error { return nil }
	}
	return originsSweep(cfg.Nodes.Self)
}

// originsSweep keeps the origins of the workspaces on this machine (self) every originsEvery, and at once when their folders change: a
// new workspace's tasks can move to another device only once its remote is known.
func originsSweep(self string) func(q db.Q, now int64) error {
	var at int64
	var read []string
	return func(q db.Q, now int64) error {
		folders, err := team.FoldersOn(q, self)
		if err != nil || (now < at+originsEvery && slices.Equal(folders, read)) {
			return err
		}
		if err := keepOwnOrigins(q, self, folders); err != nil {
			return err
		}
		at, read = now, folders
		return nil
	}
}

// keepOwnOrigins keeps what each of self's folders is cloned from and how many of its branches are only here.
func keepOwnOrigins(q db.Q, self string, folders []string) error {
	if len(folders) == 0 {
		return nil
	}
	if err := team.KeepOrigins(q, self, projectdir.Origins(folders)); err != nil {
		return err
	}
	return team.KeepUnpushed(q, self, projectdir.UnpushedOf(folders))
}

// cancelWorkspaceMove is the port of a move's cancel (action.cancel); nil when nothing can be moved.
func (p *Parts) cancelWorkspaceMove(cfg Config) func(ws string) error {
	m := p.wsMover(cfg)
	if m == nil {
		return nil
	}
	return m.Cancel
}

// moveWorkspaceNow is workspace.move.now's port; nil when nothing can be moved.
func (p *Parts) moveWorkspaceNow(cfg Config) func(ws string, interrupt func(agent string) error) error {
	m := p.wsMover(cfg)
	if m == nil {
		return nil
	}
	return m.MoveNow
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
