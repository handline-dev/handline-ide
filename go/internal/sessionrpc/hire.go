package sessionrpc

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// hireRefusal is why the caller of c may not hire an agent on machine (a node id, "" for this one), nil when they may: the owner hires
// anywhere; a member only on a machine of their own, and only once they added an AI account of their own, since an agent runs only on
// its owner's accounts.
func (e *Env) hireRefusal(c *rpc.Conn, machine string) error {
	if c.Caller.Allows("owner") {
		return nil
	}
	if machine == "" {
		machine = joined.NodeIDOf(e.Home)
	}
	mine, hasAccount, err := team.MayHireOn(e.DB, c.Caller.Actor(), machine)
	switch {
	case err != nil:
		return err
	case !mine:
		return rpc.Refused("a member hires agents only on a machine of their own", "role", "")
	case !hasAccount:
		return rpc.Refused("add your own AI account first: sign in to it on your machine", "state", "")
	}
	return nil
}

// hireInto is hireRefusal for workspace who (its key or name), on the machine it runs on; nil for a workspace there is not, which the
// create refuses itself.
func (e *Env) hireInto(c *rpc.Conn, who string) error {
	id, found, err := team.WorkspaceID(e.DB, who)
	if k, n, ok := actor.Parse(who); ok && k == actor.Workspace {
		id, found, err = n, true, nil
	}
	if err != nil || !found {
		return err
	}
	machine, _, err := team.WorkspaceMachine(e.DB, id)
	if err != nil {
		return err
	}
	return e.hireRefusal(c, machine)
}
