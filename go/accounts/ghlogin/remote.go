package ghlogin

import (
	"context"
	"errors"
	"time"

	"github.com/handline/handline/go/data/github"
)

// Remote runs GitHub logins on another machine of the cluster, which runs each with a Manager of its own. An error that is a Refusal is
// told to the person as it is.
type Remote interface {
	// Start begins person's login on node and answers it as that machine's Start does: its id there, the device page and code.
	Start(node, person string) (Login, error)
	// State is the login with id on node as it is now, never its page or code; ErrUnknown when node has no such login (it restarted).
	State(node, id string) (Login, error)
	Cancel(node, id string) error
	// Drop ends person's connection on node, and their login there if one waits.
	Drop(node, person string) error
}

// Every is how often a login on another machine is asked how it is.
const Every = 2 * time.Second

// StartOn begins a login of person's GitHub on node, this machine for "" or Self: their seats there commit and push as it.
func (m *Manager) StartOn(person, node string) (Login, error) {
	if node == "" || node == m.Self {
		return m.Start(person)
	}
	if m.Remote == nil {
		return Login{}, &Refusal{"there is no other machine to log in on"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxRun+time.Minute)
	r := &run{Login: Login{ID: newID(), Person: person, State: Waiting, Machine: node}, ctx: ctx, cancel: cancel, ended: make(chan struct{})}
	if _, err := m.register(r); err != nil {
		cancel()
		return Login{}, err
	}
	got, err := m.Remote.Start(node, person)
	if err != nil {
		why := "the login could not be started there: " + err.Error()
		if no, ok := errors.AsType[*Refusal](err); ok {
			why = no.Reason
		}
		m.unstarted(r, why)
		return Login{}, &Refusal{why}
	}
	m.mu.Lock()
	r.remoteID = got.ID
	waiting := r.State == Waiting
	if waiting {
		r.URL, r.Code = got.URL, got.Code
	}
	l := r.Login
	m.mu.Unlock()
	if !waiting { // cancelled, or the daemon is stopping, while it started there
		_ = m.Remote.Cancel(node, got.ID)
		close(r.ended)
		cancel()
		return Login{}, &Refusal{"the login was cancelled as it started"}
	}
	m.changed(person)
	go m.follow(r)
	return l, nil
}

// DropOn ends person's GitHub connection on node, this machine for "" or Self, and their login there if one waits, which would
// connect them again. The token is forgotten there only: GitHub is not told.
func (m *Manager) DropOn(person, node string) error {
	if node != "" && node != m.Self {
		if m.Remote == nil {
			return &Refusal{"there is no other machine to disconnect on"}
		}
		return m.Remote.Drop(node, person)
	}
	if l := m.Of(person); l != nil && l.Machine == "" {
		_ = m.Cancel(l.ID)
	}
	if err := github.Drop(m.Home, person); err != nil {
		return err
	}
	m.changed(person)
	return nil
}

// follow asks the login's machine how it is every Every until it has ended there, and ends it here as it ended there. A machine that
// no longer knows it restarted; one that does not answer is asked again until the login's time is up.
func (m *Manager) follow(r *run) {
	defer close(r.ended)
	defer r.cancel()
	every := m.Every
	if every <= 0 {
		every = Every
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		select {
		case <-r.ctx.Done():
			m.end(r, Failed, "the GitHub login was not finished in time")
			m.cancelThere(r)
			return
		case <-tick.C:
		}
		got, err := m.Remote.State(r.Machine, r.remoteID)
		switch {
		case errors.Is(err, ErrUnknown):
			m.end(r, Failed, "the machine lost the login: it restarted")
			return
		case err == nil && got.State == Done:
			m.mu.Lock() // done and its account in one step, so a cancel comes before both or after both
			done := r.State == Waiting
			if done {
				r.State, r.Account, r.URL, r.Code = Done, got.Account, "", ""
			}
			m.mu.Unlock()
			if done {
				m.log("github: the login of %s on %s ended done", r.Person, r.Machine)
				m.connected(r.Person, r.Machine)
				m.changed(r.Person)
			}
			return
		case err == nil && (got.State == Failed || got.State == Cancelled):
			m.end(r, got.State, got.Reason)
			return
		}
	}
}

// cancelThere ends r on its machine; a login on this machine has none.
func (m *Manager) cancelThere(r *run) {
	m.mu.Lock()
	id := r.remoteID
	m.mu.Unlock()
	if r.Machine != "" && id != "" && m.Remote != nil {
		if err := m.Remote.Cancel(r.Machine, id); err != nil {
			m.log("github: the login of %s was not cancelled on %s: %v", r.Person, r.Machine, err)
		}
	}
}
