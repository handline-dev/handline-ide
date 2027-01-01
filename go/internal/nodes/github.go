package nodes

import (
	"errors"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/internal/runner"
)

// GitHubLogins runs the people's GitHub logins on the runners (ghlogin.Remote): each runs there as a login of that machine's own, in
// its home's GitHub folder of the person, and the device page and code come back through here; nothing here keeps or logs them.
type GitHubLogins struct{ R *Registry }

func (g GitHubLogins) Start(node, person, id string) (ghlogin.Login, error) {
	name := g.R.nodeName(node)
	if why := g.R.WireWhy(node, runner.WireGitHubConnections, "connect GitHub"); why != "" {
		return ghlogin.Login{}, &ghlogin.Refusal{Reason: why}
	}
	if !g.R.State(node).Up {
		return ghlogin.Login{}, &ghlogin.Refusal{Reason: name + " is offline: connect GitHub there once it is back"}
	}
	got, err := g.R.Call(node, "runner.github.start", map[string]any{"person": person, "login_id": id})
	if err != nil {
		return ghlogin.Login{}, githubErr(name, err)
	}
	returnedID, _ := got["login_id"].(string)
	url, _ := got["url"].(string)
	code, _ := got["device_code"].(string)
	state, _ := got["state"].(string)
	if returnedID != id || (state == ghlogin.Waiting && (url == "" || code == "")) || state == "" {
		return ghlogin.Login{}, errors.New("the runner gave no login")
	}
	return ghlogin.Login{ID: id, Person: person, State: state, URL: url, Code: code}, nil
}

func (g GitHubLogins) State(node, person, id string) (ghlogin.Login, error) {
	got, err := g.R.Quick(node, "runner.github.state", map[string]any{"person": person, "login_id": id})
	if err != nil {
		return ghlogin.Login{}, githubErr(g.R.nodeName(node), err)
	}
	state, _ := got["state"].(string)
	reason, _ := got["reason"].(string)
	account, _ := got["account"].(string)
	return ghlogin.Login{ID: id, State: state, Reason: reason, Account: account}, nil
}

func (g GitHubLogins) Cancel(node, person, id string) (string, error) {
	got, err := g.R.Quick(node, "runner.github.cancel", map[string]any{"person": person, "login_id": id})
	if err != nil {
		return "", githubErr(g.R.nodeName(node), err)
	}
	state, _ := got["state"].(string)
	if state == "" {
		state = ghlogin.Cancelled
	}
	return state, nil
}

// githubErr is a runner's answer to a GitHub call as ghlogin takes it, read as a login call's (loginErr).
func githubErr(name string, err error) error {
	err = loginErr(name, err)
	if no := (*weblogin.Refusal)(nil); errors.As(err, &no) {
		return &ghlogin.Refusal{Reason: no.Reason}
	}
	if errors.Is(err, weblogin.ErrUnknown) {
		return ghlogin.ErrUnknown
	}
	return err
}
