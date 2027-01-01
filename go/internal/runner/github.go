package runner

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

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
	Check string `json:"check,omitempty"`
}

func (r *Runner) github(method string, p map[string]any) (any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	if method == "runner.github.drop" {
		return r.githubDrop(str("person"), p["through"])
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
		id := str("login_id")
		if id == "" {
			id = ghlogin.NewID()
		} // an older main computer asks without one
		if old, known := m.ByID(id); known {
			if old.Person != str("person") {
				return nil, rpc.Refused("the login belongs to another person", "state", "")
			}
			return map[string]any{"login_id": old.ID, "state": old.State, "url": old.URL, "device_code": old.Code}, nil
		}
		if old := m.Of(str("person")); old != nil && old.State == ghlogin.Waiting {
			oldNumber, oldValid := github.ConnNumber(old.ID)
			newNumber, newValid := github.ConnNumber(id)
			if oldValid && newValid && oldNumber >= newNumber {
				return nil, rpc.Refused("a newer GitHub login is in progress", "state", "")
			}
			_ = m.CancelAndWait(old.ID)
		}
		l, err := m.StartWithID(str("person"), id)
		if no, ok := errors.AsType[*ghlogin.Refusal](err); ok {
			return nil, rpc.Refused(no.Reason, "state", "")
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"login_id": l.ID, "state": l.State, "url": l.URL, "device_code": l.Code}, nil
	case "runner.github.cancel":
		id := str("login_id")
		if _, known := m.ByID(id); !known {
			if who, ok := github.Connected(r.cfg.Home, str("person")); ok && who.Conn == id && id != "" {
				return map[string]any{"accepted": true, "state": ghlogin.Done}, nil
			}
			return nil, rpc.NotFoundError(ghlogin.ErrUnknown.Error())
		}
		if err := m.CancelAndWait(id); err != nil {
			return nil, rpc.NotFoundError(err.Error())
		}
		login, _ := m.ByID(id)
		return map[string]any{"accepted": true, "state": login.State}, nil
	}
	l, ok := m.ByID(str("login_id"))
	if !ok {
		if who, found := github.Connected(r.cfg.Home, str("person")); found && who.Conn == str("login_id") && who.Conn != "" {
			return map[string]any{"state": ghlogin.Done, "account": who.Login}, nil
		}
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
func (r *Runner) githubDrop(person string, raw any) (any, error) {
	if k, _, ok := actor.Parse(person); !ok || k != actor.Person {
		return nil, rpc.BadRequestError("person is a person's key", "person", rpc.InvalidParams)
	}
	var through *int64
	if raw != nil {
		n, ok := rpc.AsInt(raw)
		if !ok || n < 0 {
			return nil, rpc.BadRequestError("through is a nonnegative login number", "through", rpc.InvalidParams)
		}
		through = &n
	}
	m := r.githubLogins()
	if m == nil {
		return nil, rpc.Refused("Handline is stopping there", "state", "")
	}
	if err := m.DropLocal(person, through); err != nil {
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
		r.ghLogins = &ghlogin.Manager{Home: r.cfg.Home, Log: r.cfg.Log,
			Changed:      func(string) { r.beatSoon(); r.wakeGitHubCheck() },
			CheckChanged: func(string) { r.beatSoon() }}
	}
	return r.ghLogins
}

// githubConnections is each person connected to GitHub here.
func (r *Runner) githubConnections() ([]BeatGitHub, []string) {
	conns, unread := github.Inventory(r.cfg.Home)
	manager := r.githubLogins()
	var out []BeatGitHub
	for _, person := range slices.Sorted(maps.Keys(conns)) {
		entry := BeatGitHub{Person: person, Who: conns[person]}
		if manager != nil {
			entry.Check = manager.CheckOf(person, entry.Who)
		}
		out = append(out, entry)
	}
	return out, unread
}

func (r *Runner) wakeGitHubCheck() {
	select {
	case r.githubCheckWake <- struct{}{}:
	default:
	}
}

func (r *Runner) githubChecks() {
	defer r.wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		if manager := r.githubLogins(); manager != nil {
			manager.CheckAll(ctx)
		}
		select {
		case <-r.stop:
			return
		case <-ticker.C:
		case <-r.githubCheckWake:
		}
	}
}
