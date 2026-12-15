package nodes

import (
	"errors"
	"slices"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
)

// GitHubLogins runs the people's GitHub logins on the runners (ghlogin.Remote): each runs there as a login of that machine's own, in
// its home's GitHub folder of the person, and the device page and code come back through here; nothing here keeps or logs them.
type GitHubLogins struct{ R *Registry }

func (g GitHubLogins) Start(node, person string) (ghlogin.Login, error) {
	name := g.R.nodeName(node)
	if !g.R.State(node).Up {
		return ghlogin.Login{}, &ghlogin.Refusal{Reason: name + " is offline: connect GitHub there once it is back"}
	}
	got, err := g.R.Call(node, "runner.github.start", map[string]any{"person": person})
	if err != nil {
		return ghlogin.Login{}, githubErr(name, err)
	}
	id, _ := got["login_id"].(string)
	url, _ := got["url"].(string)
	code, _ := got["device_code"].(string)
	if id == "" || url == "" || code == "" {
		return ghlogin.Login{}, errors.New("the runner gave no login")
	}
	return ghlogin.Login{ID: id, Person: person, State: ghlogin.Waiting, URL: url, Code: code}, nil
}

func (g GitHubLogins) State(node, id string) (ghlogin.Login, error) {
	got, err := g.R.Quick(node, "runner.github.state", map[string]any{"login_id": id})
	if err != nil {
		return ghlogin.Login{}, githubErr(g.R.nodeName(node), err)
	}
	state, _ := got["state"].(string)
	reason, _ := got["reason"].(string)
	account, _ := got["account"].(string)
	return ghlogin.Login{ID: id, State: state, Reason: reason, Account: account}, nil
}

func (g GitHubLogins) Cancel(node, id string) error {
	_, err := g.R.Quick(node, "runner.github.cancel", map[string]any{"login_id": id})
	return githubErr(g.R.nodeName(node), err)
}

func (g GitHubLogins) Drop(node, person string) error {
	name := g.R.nodeName(node)
	if !g.R.State(node).Up {
		return &ghlogin.Refusal{Reason: name + " is offline: disconnect GitHub there once it is back"}
	}
	if _, err := g.R.Call(node, "runner.github.drop", map[string]any{"person": person}); err != nil {
		err = githubErr(name, err)
		if _, ok := errors.AsType[*ghlogin.Refusal](err); ok {
			return err
		}
		g.R.log("nodes: %s did not drop the GitHub connection of %s: %v", name, person, err)
		return &ghlogin.Refusal{Reason: name + " did not answer, so GitHub may still be connected there: try again"}
	}
	g.R.githubGone(node, person)
	return nil
}

// githubGone takes person's GitHub connection out of node's kept heartbeat once it was dropped there: a launch before the next
// heartbeat would run as it, and github.list name it.
func (r *Registry) githubGone(node, person string) {
	r.mu.Lock()
	h, ok := r.beats[node]
	if ok {
		h.beat.GitHub = slices.DeleteFunc(slices.Clone(h.beat.GitHub), func(c runner.BeatGitHub) bool { return c.Person == person })
		r.beats[node] = h
	}
	r.mu.Unlock()
	if r.GitHubChanged != nil {
		r.GitHubChanged()
	}
}

// dropRemoved drops, on node, the GitHub connection of each removed person its heartbeat b names (runner.github.drop): a level trigger,
// so a runner offline when the person was removed, a login there that ended after, or a drop that failed is dropped at its next
// heartbeat.
func (r *Registry) dropRemoved(node string, b runner.Beat) {
	for _, person := range r.removedIn(b) {
		key := node + "/" + person
		r.mu.Lock()
		busy := r.dropping[key]
		if !busy {
			if r.dropping == nil {
				r.dropping = map[string]bool{}
			}
			r.dropping[key] = true
		}
		r.mu.Unlock()
		if busy { // one drop at a time: the heartbeat after it ends asks again if it failed
			continue
		}
		go func() {
			defer func() {
				r.mu.Lock()
				delete(r.dropping, key)
				r.mu.Unlock()
			}()
			if _, err := r.Call(node, "runner.github.drop", map[string]any{"person": person}); err != nil {
				r.log("nodes: %s did not drop the GitHub connection of removed %s: %v", r.nodeName(node), person, err)
			}
		}()
	}
}

// removedIn is each removed person b names connected to GitHub.
func (r *Registry) removedIn(b runner.Beat) []string {
	var out []string
	for _, c := range b.GitHub {
		k, id, ok := actor.Parse(c.Person)
		if !ok || k != actor.Person {
			continue
		}
		removed, err := team.Removed(r.DB, id)
		if err != nil && !errors.Is(err, team.ErrNoPerson) {
			r.log("nodes: whether %s is removed cannot be read: %v", c.Person, err)
		}
		if removed {
			out = append(out, c.Person)
		}
	}
	return out
}

// GitHub is each person connected to GitHub on node, as its newest heartbeat names them.
func (r *Registry) GitHub(node string) map[string]github.Who {
	r.mu.Lock()
	h := r.beats[node]
	r.mu.Unlock()
	out := map[string]github.Who{}
	for _, c := range h.beat.GitHub {
		out[c.Person] = c.Who
	}
	return out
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
