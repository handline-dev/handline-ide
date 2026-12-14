package adminwrites

import (
	"cmp"
	"errors"
	"maps"
	"slices"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// Each person connects their own GitHub account on this machine (github.connect): their seats here commit, push and call gh as it.

func (e *Env) registerGitHub(s *rpc.Server) {
	methods := map[string]rpc.Method{
		"github.connect":        {Handler: e.githubConnect, Refresh: e.refreshGitHubLogin},
		"github.connect_cancel": {Handler: e.githubConnectCancel},
		"github.list":           {Read: true, Handler: e.githubList},
	}
	for name, m := range methods {
		s.Register(name, m)
	}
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
		return nil, badParam("machine is a node id", "machine")
	}
	if err := e.mayLogInOn(c, node); err != nil {
		return nil, err
	}
	l, err := e.GitHub.StartOn(me, node)
	if no, ok := errors.AsType[*ghlogin.Refusal](err); ok {
		return nil, refused(no.Reason, "state")
	}
	if err != nil {
		return nil, refused("the GitHub login could not be started", "")
	}
	// The page and code are not kept in the request record; a retry's are refreshed from the login while it waits.
	out, err := wrote(c, "GitHub login started", map[string]any{"login_id": l.ID, "state": l.State})
	if m, ok := out.(map[string]any); ok && err == nil {
		m["url"], m["device_code"] = l.URL, l.Code
	}
	return out, err
}

// refreshGitHubLogin gives a retried github.connect the login's page and code while it still waits, and its state as it is now.
func (e *Env) refreshGitHubLogin(_ *rpc.Conn, reply map[string]any) error {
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
		return nil, badParam("login_id is a login's id", "login_id")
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

// githubList is each person's GitHub connection on each machine of the cluster (a runner's as its heartbeat names them), and the
// caller's own login since the daemon started.
func (e *Env) githubList(c *rpc.Conn, _ map[string]any) (any, error) {
	out := []map[string]any{}
	add := func(node string, conns map[string]github.Who) {
		for _, person := range slices.Sorted(maps.Keys(conns)) {
			w := conns[person]
			out = append(out, map[string]any{"person": person, "login": w.Login, "name": w.Name, "machine": node})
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
	return res, nil
}
