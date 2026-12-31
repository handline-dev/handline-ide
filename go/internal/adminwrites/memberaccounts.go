package adminwrites

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// A member adds and logs in an AI account of their own: the account is kept for them, so only their agents use it, on whichever machine
// it is logged in. They log it in where their work may start: the master, a machine of their own, or one shared with them. An owner
// adds and logs in on any machine.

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

// mayLogInOn refuses a member a login on node ("" is this machine) unless it is this machine or node's Share allows them, as
// placement asks before it starts their work there.
func (e *Env) mayLogInOn(c *rpc.Conn, node string) error {
	me := member(c)
	if me == "" || node == "" || e.Logins != nil && node == e.Logins.Self {
		return nil
	}
	share, err := settingsreg.ShareOf(e.Home, e.DB, node)
	if err != nil {
		return err
	}
	if !share.Allows(me) {
		return refused("You can log in only on a Mac of your own or one that is shared with you.", "role")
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
		return refused(e.accountLabel(acct)+" is another person's account: you can log in only your own", "role")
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

// LogOutAccountsOf logs each account kept for person, who was removed, out of every machine with the vendor's own logout under its
// folder there, and removes it. One a machine may still hold stays, still kept for them, so no other person's agent runs on it, and
// the error names it, for the daemon to try again.
func (e *Env) LogOutAccountsOf(person string) error {
	if person == "" || person == none {
		return nil
	}
	accts, err := team.AccountsOf(e.DB, person)
	if err != nil {
		return err
	}
	run := e.Run
	if run == nil {
		run = team.RunLogout
	}
	var errs []error
	for _, acct := range slices.Sorted(maps.Keys(accts)) {
		if e.LogOutElsewhere != nil {
			if err := e.LogOutElsewhere(acct); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		if _, err := (team.Accounts{Home: e.Home}).RemoveOfRemoved(e.DB, acct, run); err != nil {
			errs = append(errs, fmt.Errorf("account %s: %w", acct, err))
		}
	}
	return errors.Join(errs...)
}
