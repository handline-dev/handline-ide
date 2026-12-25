package adminwrites

import (
	"errors"
	"strings"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// accountLabel is the name the account is shown by in a sentence: its label, else its key, with its tool when another account shares the label.
func (e *Env) accountLabel(acct string) string { return team.AccountName(e.DB, e.Home, acct) }

// agentRefs is the agents keys as tokens each reader sees written out as the agent's name.
func agentRefs(keys []string) string {
	refs := make([]string, len(keys))
	for i, k := range keys {
		refs[i] = addr.Ref(k)
	}
	return strings.Join(refs, ", ")
}

// account.logout logs an account out of one machine with the vendor's own logout: this one when no machine is given, else the runner
// named. The account and its logins on the other machines stay. Refused while an agent of the account has a session on that machine.
func (e *Env) accountLogout(c *rpc.Conn, p map[string]any) (any, error) {
	acct, err := e.accountNamed(p)
	if err != nil {
		return nil, err
	}
	node, ok := p["machine"].(string)
	if v, given := p["machine"]; given && v != nil && (!ok || node == "") {
		return nil, rpc.BadParam("machine is a node id", "machine")
	}
	if me := member(c); me != "" {
		kept, err := team.KeptFor(e.DB, acct, me)
		if err != nil {
			return nil, err
		}
		if !kept {
			return nil, refused(e.accountLabel(acct)+" is another person's account: you can log out only your own", "role")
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
		return nil, refused(e.accountLabel(acct)+" has a session open there for "+agentRefs(users)+": close it first", "state")
	}
	if node == "" {
		run := e.Run
		if run == nil {
			run = team.RunLogout
		}
		logout := func() error { return accts.LogOutHere(acct, run) }
		if e.Logins != nil {
			err = e.Logins.LogOutLocal(acct, logout)
		} else {
			err = logout()
		}
	} else {
		err = e.LogOutOn(node, acct)
	}
	var no *weblogin.Refusal
	switch {
	case errors.Is(err, team.ErrNotLoggedInHere):
		return nil, refused(e.accountLabel(acct)+" is not logged in on "+sysres.OwnName(e.DB, e.Home), "state")
	case errors.As(err, &no):
		return nil, refused(no.Reason, "state")
	case err != nil:
		return nil, refused(err.Error(), "state")
	}
	if node == "" && e.LocalLoggedOut != nil {
		e.LocalLoggedOut(acct)
	}
	return wrote(c, "logged "+e.accountLabel(acct)+" out", nil)
}
