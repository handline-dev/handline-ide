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
	Start(node, person, id string) (Login, error)
	// State is the login with id on node as it is now, never its page or code; ErrUnknown when node has no such login (it restarted).
	State(node, person, id string) (Login, error)
	Cancel(node, person, id string) (string, error)
}

// Every is how often a login on another machine is asked how it is.
const Every = 2 * time.Second

// StartOn begins a login of person's GitHub on node, this machine for "" or Self: their seats there commit and push as it.
func (m *Manager) StartOn(person, node string) (Login, error) {
	return m.StartOnWithID(person, node, NewID())
}

// StartOnWithID gives a login the identity already kept by the main computer.
func (m *Manager) StartOnWithID(person, node, id string) (Login, error) {
	if id == "" {
		return Login{}, &Refusal{"the login has no identity"}
	}
	if node == "" || node == m.Self {
		return m.StartWithID(person, id)
	}
	if m.Remote == nil {
		return Login{}, &Refusal{"there is no other machine to log in on"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxRun+time.Minute)
	r := &run{Login: Login{ID: id, Person: person, State: Waiting, Machine: node}, ctx: ctx, cancel: cancel, ended: make(chan struct{})}
	if _, err := m.register(r); err != nil {
		cancel()
		return Login{}, err
	}
	got, err := m.Remote.Start(node, person, id)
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
		_, _ = m.Remote.Cancel(node, person, got.ID)
		close(r.ended)
		cancel()
		return Login{}, &Refusal{"the login was cancelled as it started"}
	}
	m.changed(person)
	go m.follow(r)
	return l, nil
}

// ResumeRemote follows a durable attempt after the main computer restarts.
func (m *Manager) ResumeRemote(person, node, id string, until time.Time) error {
	if m.Remote == nil || node == "" || node == m.Self || id == "" {
		return &Refusal{"the login cannot be resumed"}
	}
	ctx, cancel := context.WithDeadline(context.Background(), until)
	r := &run{Login: Login{ID: id, Person: person, State: Waiting, Machine: node}, ctx: ctx, cancel: cancel, ended: make(chan struct{}), remoteID: id}
	if _, err := m.register(r); err != nil {
		cancel()
		return err
	}
	go m.follow(r)
	return nil
}

// DropLocal stops a matching login and swaps out its connection, fencing newer attempts.
// A nil fence is an older main computer's request to drop everything.
func (m *Manager) DropLocal(person string, through *int64) error {
	m.mu.Lock()
	if m.dropping[person] {
		m.mu.Unlock()
		return &Refusal{"the GitHub connection is being disconnected"}
	}
	r := m.byPerson[person]
	if r != nil && r.Machine != "" {
		r = nil
	}
	if through != nil && r != nil && r.State == Waiting {
		number, valid := github.ConnNumber(r.ID)
		if valid && number > *through {
			m.mu.Unlock()
			return &Refusal{"a newer GitHub login is in progress"}
		}
	}
	if m.dropping == nil {
		m.dropping = map[string]bool{}
	}
	m.dropping[person] = true
	m.mu.Unlock()
	defer func() { m.mu.Lock(); delete(m.dropping, person); m.mu.Unlock() }()
	if r != nil {
		_ = m.CancelAndWait(r.ID)
	}
	if through == nil {
		return github.Drop(m.Home, person)
	}
	_, err := github.DropThrough(m.Home, person, *through)
	return err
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
		got, err := m.Remote.State(r.Machine, r.Person, r.remoteID)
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
		if _, err := m.Remote.Cancel(r.Machine, r.Person, id); err != nil {
			m.log("github: the login of %s was not cancelled on %s: %v", r.Person, r.Machine, err)
		}
	}
}
