package weblogin

import (
	"errors"
	"time"

	"github.com/handline/handline/go/data/team"
)

// Remote runs logins on another machine, which runs each with a Manager of its own (StartIn). An error that is a Refusal is told to the
// person as it is.
type Remote interface {
	// Start begins account's login on node and answers it as that machine's Start does: its id there, its URL and a device login's code.
	Start(node, account, vendor string) (Login, error)
	// Code hands the one-time code to the login with id on node; it is not kept or logged on the way.
	Code(node, id, code string) error
	Cancel(node, id string) error
	// State is the login with id on node as it is now, never its URL or code; ErrUnknown when node has no such login (it restarted).
	State(node, id string) (Login, error)
}

// Every is how often a login on another machine is asked how it is.
const Every = 2 * time.Second

// startRemote begins account's login on node and answers it with the URL (and code) that machine's login printed, under this daemon's
// own id for it.
func (m *Manager) startRemote(account, node, vendor string) (Login, error) {
	if m.Remote == nil {
		return Login{}, &Refusal{"there is no other machine to log in on"}
	}
	r := &run{id: newID(), account: account, node: node, state: Waiting, givesCode: team.WebLoginGivesCode(vendor), ended: make(chan struct{})}
	if err := m.register(r); err != nil {
		return Login{}, err
	}
	got, err := m.Remote.Start(node, account, vendor)
	if err != nil {
		why := "the login could not be started there: " + err.Error()
		if no := (*Refusal)(nil); errors.As(err, &no) {
			why = no.Reason
		}
		m.end(r, Failed, why)
		return Login{}, &Refusal{why}
	}
	m.mu.Lock()
	r.remoteID = got.ID
	waiting := r.state == Waiting
	var moved Login
	if waiting {
		r.url, r.deviceCode = got.URL, got.DeviceCode
		moved = m.moved(r)
	}
	m.mu.Unlock()
	if !waiting { // cancelled, or the daemon is stopping, while it started there
		m.cancelThere(r)
		return Login{}, &Refusal{"the login was cancelled as it started"}
	}
	m.changed(account, moved)
	go m.follow(r)
	return Login{ID: r.id, State: Waiting, Machine: node, URL: got.URL, DeviceCode: got.DeviceCode}, nil
}

// follow asks the login's machine how it is every Every until it has ended there, and ends it here as it ended there. A machine that
// no longer knows it restarted; one that does not answer is asked again, until MaxRun and a minute have passed.
func (m *Manager) follow(r *run) {
	every := m.Every
	if every <= 0 {
		every = Every
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	deadline := m.wait(MaxRun + time.Minute)
	for {
		select {
		case <-deadline:
			m.end(r, Failed, "the login was not finished within 10 minutes")
			m.cancelThere(r)
			return
		case <-tick.C:
		}
		m.mu.Lock()
		active, node, id := r.active(), r.node, r.remoteID
		m.mu.Unlock()
		if !active {
			return
		}
		got, err := m.Remote.State(node, id)
		switch {
		case errors.Is(err, ErrUnknown):
			m.end(r, Failed, "the machine lost the login: it restarted")
			return
		case err == nil && (got.State == Done || got.State == Failed || got.State == Cancelled):
			m.end(r, got.State, got.Reason)
			return
		}
	}
}

// codeThere hands the code to the login on its machine; a code that cannot be handed on ends the login there.
func (m *Manager) codeThere(r *run, code string) error {
	if err := m.Remote.Code(r.node, r.remoteID, code); err != nil {
		why := "the code could not be handed to the login"
		if no := (*Refusal)(nil); errors.As(err, &no) {
			why = no.Reason
		}
		m.end(r, Failed, why)
		m.cancelThere(r)
		return &Refusal{why}
	}
	return nil
}

// cancelThere ends the login on its machine, once that machine has given it an id; a login on this machine has none.
func (m *Manager) cancelThere(r *run) {
	m.mu.Lock()
	node, id := r.node, r.remoteID
	m.mu.Unlock()
	if node != "" && id != "" && m.Remote != nil {
		_ = m.Remote.Cancel(node, id)
	}
}
