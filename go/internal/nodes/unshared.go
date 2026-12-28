package nodes

import (
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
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

// UnsharedOn is the sessions the master opened on node that node's Share no longer allows, oldest first. The master's own machine and
// a Registry with no ShareOf have none.
func (r *Registry) UnsharedOn(node string) ([]Unshared, error) {
	if node == r.Self || r.ShareOf == nil {
		return nil, nil
	}
	share, err := r.ShareOf(node)
	if err != nil {
		return nil, err
	}
	opened, err := team.SessionsOpenedOn(r.DB, node)
	if err != nil {
		return nil, err
	}
	var out []Unshared
	for _, o := range opened {
		u := Unshared{session: o.Agent, Since: o.Since}
		u.Agent = u.session
		if r.local != nil {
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
