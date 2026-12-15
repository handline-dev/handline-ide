package runner

import (
	"errors"
	"maps"
	"slices"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// githubCalls are the runner.* calls of the people's GitHub connections here: the logins the master starts for its github.connect, its
// asks of how one is, and the drop of a connection its person ended or of a removed person's.
var githubCalls = map[string]bool{"runner.github.start": true, "runner.github.state": true, "runner.github.cancel": true,
	"runner.github.drop": true}

// BeatGitHub is a person's GitHub connection on the runner: the public account, never its token.
type BeatGitHub struct {
	Person string `json:"person"`
	github.Who
}

func (r *Runner) github(method string, p map[string]any) (any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	if method == "runner.github.drop" {
		return r.githubDrop(str("person"))
	}
	m := r.githubLogins()
	if m == nil {
		return nil, rpc.Refused("Handline is stopping there: connect GitHub once it is back", "state", "")
	}
	switch method {
	case "runner.github.start":
		if k, _, ok := actor.Parse(str("person")); !ok || k != actor.Person {
			return nil, rpc.BadRequestError("person is a person's key", "person", rpc.InvalidParams)
		}
		// The master starts one only when it has none for the person: one still waiting here is a login it lost (its call ended
		// before the answer came), which would refuse this one until it timed out.
		if old := m.Of(str("person")); old != nil && old.State == ghlogin.Waiting {
			_ = m.Cancel(old.ID)
		}
		l, err := m.Start(str("person"))
		if no, ok := errors.AsType[*ghlogin.Refusal](err); ok {
			return nil, rpc.Refused(no.Reason, "state", "")
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"login_id": l.ID, "state": l.State, "url": l.URL, "device_code": l.Code}, nil
	case "runner.github.cancel":
		if err := m.Cancel(str("login_id")); err != nil {
			return nil, rpc.NotFoundError(err.Error())
		}
		return map[string]any{"accepted": true}, nil
	}
	l, ok := m.ByID(str("login_id"))
	if !ok {
		return nil, rpc.NotFoundError(ghlogin.ErrUnknown.Error())
	}
	out := map[string]any{"state": l.State}
	if l.Reason != "" {
		out["reason"] = l.Reason
	}
	if l.Account != "" {
		out["account"] = l.Account
	}
	return out, nil
}

// githubDrop ends a person's GitHub connection here (github.Drop), their login first; the heartbeat it sends at once tells the
// master it is gone.
func (r *Runner) githubDrop(person string) (any, error) {
	if k, _, ok := actor.Parse(person); !ok || k != actor.Person {
		return nil, rpc.BadRequestError("person is a person's key", "person", rpc.InvalidParams)
	}
	if m := r.githubLogins(); m != nil {
		m.CancelOf(person)
	}
	if err := github.Drop(r.cfg.Home, person); err != nil {
		return nil, rpc.Refused("the GitHub connection was not dropped there: "+err.Error(), "state", "")
	}
	go func() { _ = r.SendBeat() }()
	return map[string]any{"accepted": true}, nil
}

// githubLogins is the runner's GitHub logins, made at the first, nil once the runner is stopping: a login's end sends a heartbeat at
// once, so the master sees the connection without waiting for the next one.
func (r *Runner) githubLogins() *ghlogin.Manager {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stopped {
		return nil
	}
	if r.ghLogins == nil {
		r.ghLogins = &ghlogin.Manager{Home: r.cfg.Home, Log: r.cfg.Log, Changed: func(string) { go func() { _ = r.SendBeat() }() }}
	}
	return r.ghLogins
}

// githubConnections is each person connected to GitHub here.
func (r *Runner) githubConnections() []BeatGitHub {
	conns := github.Connections(r.cfg.Home)
	var out []BeatGitHub
	for _, person := range slices.Sorted(maps.Keys(conns)) {
		out = append(out, BeatGitHub{Person: person, Who: conns[person]})
	}
	return out
}
