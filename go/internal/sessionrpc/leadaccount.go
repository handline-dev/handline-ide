package sessionrpc

import (
	"slices"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspaceLead selects settings for a new lead. A retry of a failed start keeps the lead already registered.
func (e *Env) workspaceLead(params map[string]any, by, machine, retake string) (team.RegisterOpts, error) {
	job, _ := teamcatalogue.Shipped().Job("lead")               // the job's key, which hired agents' rows hold, not the agent's name
	lead := team.RegisterOpts{Machine: machine, Role: job.Role} // a role given to the call is kept over it (leadTexts)
	account, err := createText(params, "account", optionalField)
	if err != nil || retake != "" {
		return lead, err
	}
	if actor.IsPerson(by) {
		lead.Owner = by
	}
	pin, vendor, err := e.leadAccount(account, lead.Owner, machine)
	if pin != "" {
		lead.Account, lead.Vendor = &pin, &vendor
	}
	return lead, err
}

// leadAccount honors an explicit pin. With none, use normal Claude placement if possible, or pin the lead to a logged-in Codex account.
func (e *Env) leadAccount(account, owner, machine string) (pin, vendor string, err error) {
	mine, err := team.AccountsOf(e.DB, owner)
	if err != nil {
		return "", "", err
	}
	accounts := paths.ListAccounts(e.Home)
	if account != "" {
		if !slices.Contains(accounts, account) {
			return "", "", notFound("account", account, "no such account: "+account)
		}
		if !mine[account] {
			return "", "", rpc.Refused("a workspace's lead runs only on accounts its owner added", "role", "")
		}
		vendor := team.AccountVendor(e.Home, account)
		if err := team.CheckVendor(vendor); err != nil {
			return "", "", rpc.BadParam(err.Error(), "account")
		}
		return account, vendor, nil
	}

	logins := e.LeadLogins
	logins.Home = e.Home
	var runners map[string][]string
	if machine != "" && logins.Runners != nil {
		runners = logins.Runners()
	}
	logins.Runners = nil
	for _, name := range accounts {
		if !mine[name] {
			continue
		}
		tool := team.AccountVendor(e.Home, name)
		if tool != team.DefaultVendor && tool != codex.Vendor {
			continue
		}
		if machine == "" {
			if !logins.LoggedIn(name) {
				continue
			}
		} else if !slices.Contains(runners[name], machine) || (team.Accounts{Home: e.Home}).Stalled(name) != nil {
			continue
		}
		if tool == team.DefaultVendor {
			return "", "", nil
		}
		if pin == "" {
			pin = name
		}
	}
	if pin != "" {
		return pin, codex.Vendor, nil
	}
	return "", "", nil
}
