package proposalwrites

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
)

// retireMethod is agent.retire: the founder retires an agent by the same step an approved retire proposal runs (doRetire), and the call
// answers only with how it ended. One with a session running is held until its turn ends and the call waits for it, up to RetireWait.
// A workspace's lead goes like any agent: the oldest other agent there leads it from then on (team.NextLead).
func (e *Env) retireMethod(c *rpc.Conn, params map[string]any) (any, error) {
	agent, _ := params["agent"].(string)
	if agent == "" {
		return nil, rpc.BadRequestError("agent is an agent's name", "agent", rpc.InvalidParams)
	}
	if !slices.Contains(paths.ListAgents(e.Home), agent) {
		return nil, rpc.SettledGone("agent", agent) // retired already, here or on another device
	}
	live, ok := map[string]bool(nil), false
	if e.Live != nil {
		live, ok = e.Live()
	}
	if !ok {
		return nil, rpc.Refused("could not confirm whether "+addr.Ref(agent)+" has a session running just now - try again in a moment.", "state", "")
	}
	choice, _ := params["worktree"].(string)
	if v, has := params["worktree"]; has && choice != worktreeprune.Save && choice != worktreeprune.Force {
		return nil, rpc.BadRequestError(fmt.Sprintf("worktree is save or force, not %v", v), "worktree", rpc.InvalidParams)
	}
	if choice == "" {
		if err := e.refuseHeldWork(agent); err != nil {
			return nil, err
		}
	}
	mine, err := worktreeprune.Of(e.DB, agent)
	if err != nil {
		return nil, err
	}
	if _, refused, err := worktreeprune.Leaving(e.DB, agent, mine, choice); err != nil || refused != "" {
		if err != nil {
			return nil, err
		}
		return nil, rpc.Refused(refused, "worktree", "")
	}
	if live[agent] {
		// Held as the founder's own approved proposal, so SweepHeld retires it when its turn ends.
		prop, err := newProp("retire", agent, c.Caller.Actor(), "retired by the owner")
		if err == nil && choice != "" {
			prop.set("worktree", choice)
		}
		if err == nil {
			err = e.recordDecision(prop.id(), "approved", prop.subject(), answerAll([]string{agent}, choice), nil, "")
		}
		if err != nil {
			return nil, err
		}
		if err := prop.move(eventAllow); err != nil {
			return nil, err
		}
		got, done := e.await(prop.id())
		defer done()
		if err := e.hold(prop, []string{agent}); err != nil {
			return nil, err
		}
		if o, ended := e.waitHeld(prop.id(), got, c.Done(), e.Wait); ended {
			return e.retired(c, o.ok, o.said)
		}
		return nil, rpc.Refused(addr.Ref(agent)+" is still in its turn, so nothing was deleted; retire it again once the turn ends.", "state", "")
	}
	prop := &Prop{pairs: []yamlcompat.Pair{{Key: "kind", Val: "retire"}, {Key: "agent", Val: agent},
		{Key: "id", Val: fmt.Sprintf("%x", time.Now().UnixNano())}}}
	if choice != "" {
		prop.set("worktree", choice)
	}
	ok, said, err := e.run(prop)
	if err != nil {
		return nil, err
	}
	return e.retired(c, ok, said)
}

// retired is agent.retire's answer once the retire has run: done, or refused with why.
func (e *Env) retired(c *rpc.Conn, ok bool, said string) (any, error) {
	if !ok {
		return nil, rpc.Refused(said, "state", "")
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "said": said}, nil
	})
}

// refuseHeldWork refuses a retire the founder asked for while a worktree of the agents holds work and they gave no answer for it: the
// app asks them there and then, and calls again with worktree (save or force). Nothing is
// retired. gate dirty, with each worktree's path and what it holds.
func (e *Env) refuseHeldWork(agents ...string) error {
	var list []any
	var said []string
	for _, agent := range agents {
		held, err := worktreeprune.Holding(e.DB, agent)
		if err != nil {
			return err
		}
		for _, h := range held {
			list = append(list, map[string]any{"path": h.Path, "files_changed": h.Files, "commits_ahead": h.Commits})
			said = append(said, fmt.Sprintf("%s (%d files changed, %d commits not on %s)", h.Path, h.Files, h.Commits, h.Base))
		}
	}
	if len(list) == 0 {
		return nil
	}
	who := addr.Ref(agents[0]) + "'s"
	if len(agents) > 1 {
		who = "The agents'"
	}
	r := rpc.Refused(who+" worktrees hold work: "+strings.Join(said, "; ")+". Say save or force in worktree to delete it with them gone.", "dirty", "")
	r.Data["worktrees"] = list
	return r
}

// answerAll is the founder's one worktree answer (save, force or none) for each of agents, as recordDecision keeps it.
func answerAll(agents []string, choice string) map[string]string {
	if choice == "" {
		return nil
	}
	out := map[string]string{}
	for _, a := range agents {
		out[a] = choice
	}
	return out
}
