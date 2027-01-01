package adminwrites

import (
	"cmp"
	"context"
	"errors"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// Each person connects their own GitHub account on this machine (github.connect): their seats here commit, push and call gh as it.

func (e *Env) registerGitHub(s *rpc.Server) {
	methods := map[string]rpc.Method{
		"github.connect":    {Handler: e.githubConnect, Fresh: e.freshGitHubLogin},
		"github.disconnect": {Handler: e.githubDisconnect},
		"github.list":       {Read: true, Handler: e.githubList},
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
	if node == "" {
		node = e.GitHub.Self
	}
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	now := time.Now().Unix()
	connection, err := githubconn.BeginTo(tx, me, node, now)
	if err != nil {
		return nil, refused(err.Error(), "state")
	}
	began, created, beginErr := actions.Begin(tx, actions.KindGitHub, me, "", ghlogin.Waiting, map[string]any{"machine": node, "login_id": connection.Attempt}, now, actions.Cancellable())
	if beginErr != nil {
		return nil, refused("a GitHub login is already in progress", "state")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	endBegun := func(why string) {
		_, _ = githubconn.Apply(e.DB, me, node, githubconn.Event{Kind: githubconn.Cancel, Attempt: connection.Attempt})
		if beginErr == nil && created {
			_, _ = actions.End(e.DB, began.ID, actions.Failed, why, time.Now().Unix())
		}
	}
	l, err := e.GitHub.StartOnWithID(me, node, connection.Attempt)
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
	state, err := e.GitHub.CancelResult(id)
	if err != nil {
		return nil, notFound("login", id, "no such login: "+id)
	}
	if state != ghlogin.Done {
		node := cmp.Or(l.Machine, e.GitHub.Self)
		row, err := githubconn.Get(e.DB, l.Person, node)
		if err != nil {
			return nil, err
		}
		if row.Attempt == id {
			if _, err := githubconn.Apply(e.DB, l.Person, node, githubconn.Event{Kind: githubconn.Cancel, Attempt: id}); err != nil {
				return nil, err
			}
		}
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
	me := devices.PersonOf(c)
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	row, err := githubconn.Get(tx, me, node)
	if err != nil {
		return nil, err
	}
	if row.Login != login || (row.State != githubconn.Connected && row.State != githubconn.Refused) {
		rows, err := githubconn.List(tx)
		if err != nil {
			return nil, err
		}
		for _, other := range rows {
			if other.Node == node && other.Person != me && other.Login == login && (other.State == githubconn.Connected || other.State == githubconn.Refused) {
				return nil, refused("this GitHub connection is another person's", "role")
			}
		}
		return nil, notFound("connection", login, login+" is not connected on that machine")
	}
	result, err := githubconn.ApplyTo(tx, me, node, githubconn.Event{Kind: githubconn.Disconnect})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if e.GitHubChanged != nil {
		e.GitHubChanged()
	}
	if row.Attempt != "" {
		_, _ = e.GitHub.CancelResult(row.Attempt)
	}
	if e.GitHubDrop != nil && result.Drop {
		e.GitHubDrop(node, me, result.Through)
	}
	return wrote(c, "GitHub disconnected", nil)
}

// githubList is each person's GitHub connection on each machine of the cluster (a runner's as its heartbeat names them), and the
// caller's own login since the daemon started.
func (e *Env) githubList(c *rpc.Conn, _ map[string]any) (any, error) {
	out := []map[string]any{}
	rows, err := githubconn.List(e.DB)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.State == githubconn.NotConnected {
			continue
		}
		machine, _ := db.NodeName(e.DB, row.Node, sysres.MachineName())
		switch {
		case machine == "" && row.Node == e.GitHub.Self:
			machine = sysres.OwnName(e.DB, e.Home)
		case machine == "":
			machine = row.Node
		}
		state := string(row.State)
		if row.Attempt != "" {
			state = "connecting"
		}
		entry := map[string]any{"person": row.Person, "login": row.Login, "name": row.Name, "machine": row.Node, "machine_name": machine, "state": state, "reason": nil}
		if row.State == githubconn.Refused {
			entry["reason"] = "ended"
		}
		out = append(out, entry)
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
