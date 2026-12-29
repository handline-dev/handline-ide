package nodes

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

// Unshared is a session running on a machine whose Share no longer allows the person it runs for (the owner of its agent): the same
// rule as the launch check, read for a session that started before the Share was narrowed.
type Unshared struct {
	Agent  string // its key
	Person string // whose it runs for
	Task   int64  // the task it works on, 0 for none
	Since  int64  // when its session opened (unix seconds)

	session string // the agent as node_sessions keeps it, which Fence is keyed by
}

// UnsharedOn is the sessions on node that node's Share no longer allows, oldest first: the ones the master opened there, and on the
// master's own machine the ones running here. A Registry with no ShareOf has none.
func (r *Registry) UnsharedOn(node string) ([]Unshared, error) {
	if r.ShareOf == nil {
		return nil, nil
	}
	share, err := r.ShareOf(node)
	if err != nil {
		return nil, err
	}
	return r.UnsharedUnder(node, share)
}

// UnsharedUnder is the sessions on node that share would not allow: UnsharedOn for a Share not yet written, so the one rule
// (Share.Allows) decides both what is left and what a change would leave.
func (r *Registry) UnsharedUnder(node string, share Share) ([]Unshared, error) {
	opened, err := r.sessionsOpenedOn(node)
	if err != nil {
		return nil, err
	}
	var out []Unshared
	for _, o := range opened {
		u := Unshared{session: o.Agent, Since: o.Since}
		u.Agent = u.session
		if node == r.Self {
			if key, err := paths.AgentKeyIn(r.DB, u.session); err != nil {
				return nil, err
			} else if key != "" {
				u.Agent = key
			}
		} else if r.local != nil {
			u.Agent = r.local().AgentCaller(u.session).Key
		}
		if u.Person, err = r.PersonOfAgent(u.Agent); err != nil {
			return nil, fmt.Errorf("unshared on %s: %w", node, err)
		}
		if share.Allows(u.Person) {
			continue
		}
		if u.Task, err = db.DoingTask(r.DB, u.Agent); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

// sessionsOpenedOn is the sessions open on node: the master opened them there, or on its own machine they run here.
func (r *Registry) sessionsOpenedOn(node string) ([]team.OpenedSession, error) {
	if node != r.Self {
		return team.SessionsOpenedOn(r.DB, node)
	}
	here, err := db.OpenSessionsHere(r.DB)
	if err != nil {
		return nil, err
	}
	terminals, err := db.OpenAgentTerminals(r.DB)
	if err != nil {
		return nil, err
	}
	since := map[string]int64{}
	for _, t := range terminals {
		since[t.Agent] = t.OpenedAt
	}
	out := make([]team.OpenedSession, 0, len(here))
	for _, s := range here {
		out = append(out, team.OpenedSession{Agent: s.Agent, Since: since[s.Agent]})
	}
	slices.SortStableFunc(out, func(a, b team.OpenedSession) int { return cmp.Compare(a.Since, b.Since) })
	return out, nil
}

// PersonOfAgent is the person agent (its key) runs for: its owner, the install's owner for one with none.
func (r *Registry) PersonOfAgent(agent string) (string, error) {
	kind, id, ok := actor.Parse(agent)
	if !ok || kind != actor.Agent {
		return "", fmt.Errorf("%s is not an agent's key", agent)
	}
	owner, err := team.AgentOwner(r.DB, id)
	if err != nil {
		return "", err
	}
	if owner != "" {
		return owner, nil
	}
	person, err := actor.Owner(r.DB)
	if errors.Is(err, actor.ErrNoOwner) {
		return "", nil
	}
	return person, err
}

// sessionKeyOn is whether agent (its key) has a session on node.
func (r *Registry) sessionKeyOn(node, agent string) (bool, error) {
	if node == r.Self {
		here, err := db.OpenSessionsHere(r.DB)
		if err != nil {
			return false, err
		}
		for _, s := range here {
			if key, err := paths.AgentKeyIn(r.DB, s.Agent); err != nil {
				return false, err
			} else if s.Agent == agent || key == agent {
				return true, nil
			}
		}
		return false, nil
	}
	on, err := r.agentsOn(node)
	if err != nil {
		return false, err
	}
	for _, a := range on {
		if a == agent || r.local != nil && r.local().AgentCaller(a).Key == agent {
			return true, nil
		}
	}
	return false, nil
}

// PersonOfNode is the person whose machine node is, "" for none.
func (r *Registry) PersonOfNode(node string) (string, error) {
	_, _, person, err := db.NodeShare(r.DB, node)
	if err != nil || !person.Valid {
		return "", err
	}
	return actor.Key(actor.Person, person.Int64), nil
}
