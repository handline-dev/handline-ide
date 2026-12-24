package adminwrites

import (
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// account.add and account.remove: the account's directory made and linked to the
// shared files with nothing logged in, and the sequence of `hl account remove`. The login is account.login's; trusting the agents'
// worktrees on the new account is settings.trust's.

func (e *Env) accountAdd(c *rpc.Conn, p map[string]any) (any, error) {
	vendor := ""
	if v := p["vendor"]; v != nil {
		var ok bool
		if vendor, ok = v.(string); !ok || vendor == "" {
			return nil, rpc.BadParam("vendor is the tool the account is for", "vendor")
		}
	}
	return e.addAccount(c, p, vendor, nil, func(acct string) string {
		return fmt.Sprintf("registered account '%s'; log it in from the app's AI accounts page", acct)
	})
}

// accountsDiscover is accounts.discover: the logins already on this Mac an account could use.
func (e *Env) accountsDiscover(*rpc.Conn, map[string]any) (any, error) {
	found := []any{}
	for _, f := range team.Discover() {
		var in any
		if f.LoggedIn != nil {
			in = *f.LoggedIn
		}
		found = append(found, map[string]any{"vendor": f.Vendor, "source": f.Source, "installed": f.Installed, "logged_in": in, "adoptable": f.Adoptable})
	}
	return map[string]any{"found": found}, nil
}

// accountAdopt is account.adopt: an account that uses a codex login accounts.discover found.
func (e *Env) accountAdopt(c *rpc.Conn, p map[string]any) (any, error) {
	vendor, _ := p["vendor"].(string)
	source, ok := p["source"].(string)
	if !ok || source == "" {
		return nil, rpc.BadParam("source is a login accounts.discover found", "source")
	}
	link, err := team.AdoptLink(vendor, source)
	switch {
	case errors.Is(err, team.ErrNotAdoptable):
		return nil, rpc.BadParam(err.Error(), "vendor")
	case errors.Is(err, team.ErrNoSource):
		return nil, notFound("source", source, "no such login on "+sysres.OwnName(e.DB, e.Home)+": "+source)
	case errors.Is(err, team.ErrSourceLoggedOut):
		return nil, refused(err.Error(), "state")
	case err != nil:
		return nil, err
	}
	return e.addAccount(c, p, vendor, []team.Link{link}, func(acct string) string {
		return fmt.Sprintf("registered account '%s', logged in as %s", acct, source)
	})
}

// addAccount adds the account the params name, or account<n> when they name none, moving past a name in use, with links in its config
// dir; said is the reply for the name.
func (e *Env) addAccount(c *rpc.Conn, p map[string]any, vendor string, links []team.Link, said func(acct string) string) (any, error) {
	acct, named := "", p["account"] != nil
	if named {
		var ok bool
		if acct, ok = p["account"].(string); !ok || acct == "" {
			return nil, rpc.BadParam("account is the new account's name", "account")
		}
	}
	me := member(c)
	if me == none {
		return nil, refused("an account is kept for a person, and this caller is none", "role")
	}
	if me == "" { // an owner's account is theirs; one added with no person calling (hl, the local app) is the install owner's
		me = devices.PersonOf(c)
	}
	accts := team.Accounts{Home: e.Home, Owner: me}
	var err error
	if named {
		_, err = accts.Add(acct, vendor, links...)
	} else {
		for n := len(paths.ListAccounts(e.Home)) + 1; ; n++ {
			acct = fmt.Sprintf("account%d", n)
			if _, err = accts.Add(acct, vendor, links...); !errors.Is(err, team.ErrAccountExists) {
				break
			}
		}
	}
	var unknown *team.UnknownVendor
	switch {
	case errors.Is(err, team.ErrBadAccountName):
		return nil, rpc.BadParam(err.Error(), "account")
	case errors.As(err, &unknown):
		return nil, rpc.BadParam(err.Error(), "vendor")
	case errors.Is(err, team.ErrAccountExists):
		return nil, refused(err.Error(), "state")
	case err != nil:
		return nil, refused(err.Error(), "")
	}
	if e.Logins != nil { // a name used before starts afresh
		e.Logins.Forget(acct)
		if len(links) == 0 {
			e.Logins.Added(acct)
		}
	}
	ask, _ := team.AccountPlacementAsk(e.DB, acct) // unread, the account is made all the same: its rows ask at the next read of the list
	out, err := wrote(c, said(acct), map[string]any{"account": acct, "placement_ask": ask})
	if err == nil && e.Changed != nil {
		for _, a := range e.toldWith(acct, ask) {
			e.Changed(a)
		}
	}
	return out, err
}

// toldWith is the accounts an add of acct tells the accounts topic of: acct, and when the add asks its person about placement, each of
// their other accounts, whose rows now ask too.
func (e *Env) toldWith(acct string, ask bool) []string {
	if !ask {
		return []string{acct}
	}
	others, err := team.HoldersOtherAccounts(e.DB, acct)
	if err != nil {
		return []string{acct}
	}
	return append([]string{acct}, others...)
}

func (e *Env) accountRemove(c *rpc.Conn, p map[string]any) (any, error) {
	acct, err := e.accountNamed(p)
	if rpc.IsNotFound(err) {
		name, _ := p["account"].(string)
		return nil, rpc.SettledGone("account", name)
	} else if err != nil {
		return nil, err
	}
	if me := member(c); me != "" {
		kept, err := team.KeptFor(e.DB, acct, me)
		if err != nil {
			return nil, err
		}
		if !kept {
			return nil, refused(e.accountLabel(acct)+" is another person's account: you can remove only your own", "role")
		}
	}
	dry, _, err := flagParam(p, "dry_run")
	if err != nil {
		return nil, err
	}
	confirm := ""
	if v := p["confirm"]; v != nil {
		s, ok := v.(string)
		if !ok {
			return nil, rpc.BadParam("confirm is the account's name", "confirm")
		}
		confirm = s
	}
	accts := team.Accounts{Home: e.Home}
	if dry {
		would, lines, err := accts.RemovePreview(e.DB, acct)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": strings.Join(lines, "\n"), "would_remove": would, "plan": lines}, nil
	}
	if strings.TrimSpace(confirm) != acct {
		return nil, rpc.BadParam(fmt.Sprintf("confirm is the account's name, %q, as the owner typed it", acct), "confirm")
	}
	run := e.Run
	if run == nil {
		run = team.RunLogout
	}
	var elsewhere map[string][]string
	if e.LoginsElsewhere != nil {
		if elsewhere, err = e.LoginsElsewhere(acct); err != nil {
			return nil, err
		}
	}
	said, err := accts.Remove(e.DB, acct, run, elsewhere)
	var no *team.RemoveRefused
	if errors.As(err, &no) {
		return nil, refused(no.Why, "state")
	}
	if err != nil {
		return nil, err
	}
	if e.LogOutLeft != nil {
		e.LogOutLeft()
	}
	if rid, ok := p["request_id"].(string); ok {
		if err := c.RecordWrite("account.remove", rid); err != nil {
			return nil, err
		}
	}
	return map[string]any{"accepted": true, "said": said}, nil
}
