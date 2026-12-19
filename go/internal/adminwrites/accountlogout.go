package adminwrites

import (
	"errors"
	"strings"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// account.logout logs an account out of one machine with the vendor's own logout: this one when no machine is given, else the runner
// named. The account and its logins on the other machines stay. Refused while an agent of the account has a session on that machine.
func (e *Env) accountLogout(c *rpc.Conn, p map[string]any) (any, error) {
	acct, err := e.accountNamed(p)
	if err != nil {
		return nil, err
	}
	node, ok := p["machine"].(string)
	if v, given := p["machine"]; given && v != nil && (!ok || node == "") {
		return nil, badParam("machine is a node id", "machine")
	}
	if me := member(c); me != "" {
		kept, err := team.KeptFor(e.DB, acct, me)
		if err != nil {
			return nil, err
		}
		if !kept {
			return nil, refused(acct+" is another person's account: you can log out only your own", "role")
		}
	}
	if node == joined.NodeIDOf(e.Home) {
		node = ""
	}
	if node != "" && e.LogOutOn == nil {
		return nil, refused("no other machine is reached from here", "state")
	}
	accts := team.Accounts{Home: e.Home}
	users, err := accts.UsersOn(e.DB, acct, node)
	if err != nil {
		return nil, err
	}
	if len(users) > 0 {
		return nil, refused(acct+" has a session open there for "+strings.Join(users, ", ")+": close it first", "state")
	}
	if node == "" {
		run := e.Run
		if run == nil {
			run = team.RunLogout
		}
		err = accts.LogOutHere(acct, run)
	} else {
		err = e.LogOutOn(node, acct)
	}
	var no *weblogin.Refusal
	switch {
	case errors.Is(err, team.ErrNotLoggedInHere):
		return nil, refused(acct+" is not logged in on "+sysres.OwnName(e.DB, e.Home), "state")
	case errors.As(err, &no):
		return nil, refused(no.Reason, "state")
	case err != nil:
		return nil, refused(err.Error(), "state")
	}
	return wrote(c, "logged "+acct+" out", nil)
}
