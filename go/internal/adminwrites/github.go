package adminwrites

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// Each person connects their own GitHub account on this machine (github.connect): their seats here commit, push and call gh as it.

func (e *Env) registerGitHub(s *rpc.Server) {
	methods := map[string]rpc.Method{
		"github.connect":        {Handler: e.githubConnect, Fresh: e.freshGitHubLogin},
		"github.connect_cancel": {Handler: e.githubConnectCancel},
		"github.disconnect":     {Handler: e.githubDisconnect},
		"github.list":           {Read: true, Handler: e.githubList},
	}
	for name, m := range methods {
		s.Register(name, m)
	}
	e.cancelsAs(actions.KindGitHub, e.githubConnectCancel)
}

// githubConnect starts a GitHub device login of the caller's own, on the machine given (this one when none): a connection is a person's,
// so no one connects another's.
func (e *Env) githubConnect(c *rpc.Conn, p map[string]any) (any, error) {
	me := devices.PersonOf(c)
	if me == "" {
		return nil, refused("a GitHub connection is a person's: this caller is no person", "role")
	}
	node, ok := p["machine"].(string)
	if v, given := p["machine"]; given && v != nil && (!ok || node == "") {
		return nil, rpc.BadParam("machine is a node id", "machine")
	}
	if err := e.mayLogInOn(c, node); err != nil {
		return nil, err
	}
	// Begun before the login runs, so one that ends at once finds the action to end; the daemon ends it as the login moves.
	began, created, beginErr := actions.Begin(e.DB, actions.KindGitHub, me, "", ghlogin.Waiting, map[string]any{"machine": node}, time.Now().Unix(), actions.Cancellable())
	endBegun := func(why string) {
		if beginErr == nil && created {
			_, _ = actions.End(e.DB, began.ID, actions.Failed, why, time.Now().Unix())
		}
	}
	l, err := e.GitHub.StartOn(me, node)
	if no, ok := errors.AsType[*ghlogin.Refusal](err); ok {
		endBegun(no.Reason)
		return nil, refused(no.Reason, "state")
	}
	if err != nil {
		endBegun("The GitHub login could not be started.")
		return nil, refused("the GitHub login could not be started", "")
	}
	if beginErr == nil && created {
		_ = actions.SetFacts(e.DB, began.ID, map[string]any{"machine": node, "login_id": l.ID})
	}
	res := map[string]any{"login_id": l.ID, "state": l.State}
	if beginErr == nil {
		res["action"] = began.Listed()
	}
	return wrote(c, "GitHub login started", res)
}

// freshGitHubLogin adds to github.connect's reply, once it is kept, the login's state as it is now and, while it waits, its page and
// code: the kept reply never holds them.
func (e *Env) freshGitHubLogin(_ *rpc.Conn, reply map[string]any) error {
	e.freshAction(reply)
	id, _ := reply["login_id"].(string)
	if l, ok := e.GitHub.ByID(id); ok {
		reply["state"] = l.State
		if l.State == ghlogin.Waiting {
			reply["url"], reply["device_code"] = l.URL, l.Code
		}
	}
	return nil
}

// githubConnectCancel stops a login of the caller's own; one that ended is accepted.
func (e *Env) githubConnectCancel(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["login_id"].(string)
	if !ok || id == "" {
		return nil, rpc.BadParam("login_id is a login's id", "login_id")
	}
	l, known := e.GitHub.ByID(id)
	if !known {
		return nil, notFound("login", id, "no such login: "+id)
	}
	if l.Person != devices.PersonOf(c) {
		return nil, refused("this GitHub login is another person's", "role")
	}
	if err := e.GitHub.Cancel(id); err != nil {
		return nil, notFound("login", id, "no such login: "+id)
	}
	return wrote(c, "GitHub login cancelled", nil)
}

// githubDisconnect ends the caller's own connection as login on machine: the token is forgotten there, not revoked at GitHub.
func (e *Env) githubDisconnect(c *rpc.Conn, p map[string]any) (any, error) {
	login, _ := p["login"].(string)
	if login == "" {
		return nil, rpc.BadParam("login is the GitHub login connected", "login")
	}
	node, _ := p["machine"].(string)
	if node == "" {
		return nil, rpc.BadParam("machine is a node id", "machine")
	}
	conns := map[string]github.Who{}
	if node == e.GitHub.Self {
		conns = github.Connections(e.Home)
	} else if e.GitHubOn != nil {
		conns = e.GitHubOn(node)
	}
	me := devices.PersonOf(c)
	if conns[me].Login != login {
		for _, w := range conns {
			if w.Login == login {
				return nil, refused("this GitHub connection is another person's", "role")
			}
		}
		return nil, notFound("connection", login, login+" is not connected on that machine")
	}
	err := e.GitHub.DropOn(me, node)
	if no, ok := errors.AsType[*ghlogin.Refusal](err); ok {
		return nil, refused(no.Reason, "state")
	}
	if err != nil {
		return nil, refused("GitHub could not be disconnected", "")
	}
	return wrote(c, "GitHub disconnected", nil)
}

// githubList is each person's GitHub connection on each machine of the cluster (a runner's as its heartbeat names them), and the
// caller's own login since the daemon started.
func (e *Env) githubList(c *rpc.Conn, _ map[string]any) (any, error) {
	out := []map[string]any{}
	add := func(node string, conns map[string]github.Who) {
		machine, _ := db.NodeName(e.DB, node, sysres.MachineName())
		switch {
		case machine == "" && node == e.GitHub.Self:
			machine = sysres.OwnName(e.DB, e.Home)
		case machine == "":
			machine = node
		}
		for _, person := range slices.Sorted(maps.Keys(conns)) {
			w := conns[person]
			out = append(out, map[string]any{"person": person, "login": w.Login, "name": w.Name, "machine": node, "machine_name": machine})
		}
	}
	add(e.GitHub.Self, github.Connections(e.Home))
	if e.GitHubOn != nil {
		nodes, err := team.MachinesInCluster(e.DB, e.GitHub.Self)
		if err != nil {
			return nil, err
		}
		for _, node := range nodes {
			add(node, e.GitHubOn(node))
		}
	}
	res := map[string]any{"connections": out}
	if l := e.GitHub.Of(devices.PersonOf(c)); l != nil {
		login := map[string]any{"login_id": l.ID, "state": l.State, "machine": cmp.Or(l.Machine, e.GitHub.Self)}
		if l.Reason != "" {
			login["reason"] = l.Reason
		}
		if l.Account != "" {
			login["account"] = l.Account
		}
		res["login"] = login
	}
	if last, found, err := actions.Last(e.DB, actions.KindGitHub, devices.PersonOf(c)); err != nil {
		return nil, err
	} else if found {
		res["last_action"] = last.Listed()
	}
	return res, nil
}

// freshAction replaces the action a kept reply holds with the row as it stands now, so a retry never reads a login as running that ended.
func (e *Env) freshAction(reply map[string]any) {
	started, _ := reply["action"].(map[string]any)
	var id int64
	switch v := started["id"].(type) { // a kept reply comes back from JSON as a float
	case int64:
		id = v
	case float64:
		id = int64(v)
	default:
		return
	}
	if row, err := actions.Get(e.DB, id); err == nil {
		reply["action"] = row.Listed()
	}
}
