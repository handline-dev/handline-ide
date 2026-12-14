package adminwrites

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// A member adds and logs in an AI account of their own, on a machine of their own: the account is kept for them, so only their agents
// use it. An owner adds and logs in as before, on any machine.

// member is the person calling when they are a member, "" for an owner, whom nothing here limits; a caller who is neither an owner nor
// a person is none, which owns no machine and no account.
func member(c *rpc.Conn) string {
	if c.Caller.Role == "owner" {
		return ""
	}
	if me := devices.PersonOf(c); me != "" {
		return me
	}
	return none
}

// none is the member a caller with no person is: no key a machine or an account is kept for.
const none = "-"

// mayLogInOn refuses a member a login on node ("" is this machine) unless the machine is theirs.
func (e *Env) mayLogInOn(c *rpc.Conn, node string) error {
	me := member(c)
	if me == "" {
		return nil
	}
	if node == "" && e.Logins != nil {
		node = e.Logins.Self
	}
	mine, _, err := team.MayHireOn(e.DB, me, node)
	if err != nil {
		return err
	}
	if !mine {
		return refused("you can log in an account only on a machine of your own", "role")
	}
	return nil
}

// mayUseAccount refuses a member an account that is not kept for them.
func (e *Env) mayUseAccount(c *rpc.Conn, acct string) error {
	me := member(c)
	if me == "" {
		return nil
	}
	kept, err := team.KeptFor(e.DB, acct, me)
	if err != nil {
		return err
	}
	if !kept {
		return refused(acct+" is another person's account: you can log in only your own", "role")
	}
	return nil
}

// mayUseLogin refuses a member a login of an account not kept for them; an unknown login is left to the call, which says so.
func (e *Env) mayUseLogin(c *rpc.Conn, id string) error {
	if member(c) == "" || e.Logins == nil {
		return nil
	}
	l, ok := e.Logins.ByID(id)
	if !ok {
		return nil
	}
	return e.mayUseAccount(c, l.Account)
}
