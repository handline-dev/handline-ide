package reads

import (
	"sync"
	"time"

	"github.com/handline/handline/go/data/states"
)

// accountLogins shares the login checks made for this account view with its forecast.
func (e *Env) accountLogins(accounts []string) func(string) (bool, bool) {
	type loginState struct{ loggedIn, known bool }
	checked := make(map[string]loginState, len(accounts))
	for _, account := range accounts {
		loggedIn, known := e.loginState(account)
		checked[account] = loginState{loggedIn: loggedIn, known: known}
	}
	observed := e.observedLogins()
	return func(account string) (bool, bool) {
		if state, ok := checked[account]; ok {
			return state.loggedIn, state.known
		}
		return observed.State(account)
	}
}

// LoginObservations lets status use recent local login checks made by account reads without running a vendor tool itself.
// The zero value is ready.
type LoginObservations struct {
	mu       sync.Mutex
	accounts map[string]loginObservation
}

type loginObservation struct {
	at              time.Time
	loggedIn, known bool
	logout          bool // a completed logout, superseded by a confirmed login
}

func (observations *LoginObservations) check(account string, probe func(string) (bool, bool)) (bool, bool) {
	at := time.Now()
	loggedIn, known := probe(account)
	current := observations.record(account, loginObservation{at: at, loggedIn: loggedIn, known: known})
	return current.loggedIn, current.known
}

// LoggedOut records a successful logout on the daemon's machine.
func (observations *LoginObservations) LoggedOut(account string) {
	observations.record(account, loginObservation{at: time.Now(), known: true, logout: true})
}

func (observations *LoginObservations) record(account string, state loginObservation) loginObservation {
	observations.mu.Lock()
	defer observations.mu.Unlock()
	if observations.accounts == nil {
		observations.accounts = make(map[string]loginObservation)
	}
	last := observations.accounts[account]
	if state.at.Before(last.at) {
		return last
	}
	if last.logout && (!state.known || !state.loggedIn) {
		state.loggedIn = false
		state.known, state.logout = true, true
	}
	observations.accounts[account] = state
	return state
}

func (observations *LoginObservations) state(account string) (bool, bool) {
	observations.mu.Lock()
	defer observations.mu.Unlock()
	last := observations.accounts[account]
	if !last.logout && time.Since(last.at) >= states.LoginCheckCooldownS*time.Second {
		return false, false
	}
	return last.loggedIn, last.known
}
