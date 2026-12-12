package termlogin

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// The login states the accounts topic reports.
const (
	Waiting   = "waiting"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

// Refusal is why a login was not started; the method turns it into a refusal with gate `state`.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

// ErrUnknown is a login id this daemon never issued.
var ErrUnknown = errors.New("no such login")

// Login is a login as the accounts topic reports it.
type Login struct {
	ID    string
	State string
	// Machine is the node the login runs on, "" for this one; Terminal is its window's handle while it waits.
	Machine, Terminal string
	// Reason is why the login failed, one plain line; empty otherwise.
	Reason string
	// Seq numbers the moves of all logins in the order they were made, on a login handed to Changed; it is 0 elsewhere.
	Seq uint64
}

// Manager starts, ends and remembers the logins this daemon's app asks for, on this machine and on its runners.
type Manager struct {
	Home string
	// Self is this machine's node id: a login asked for on it is this machine's.
	Self string
	// Local opens a login window on this machine; its Host is the daemon's terminal host, which also lists and closes a runner's
	// windows by their runner handle.
	Local Opener
	// Remote opens the login of account on node and answers its window's handle as Local.Host names it; nil: there are no runners.
	Remote func(node, account, vendor string) (handle string, err error)
	// Ended is how a runner's login window ended, asked once it is gone: done when its credential was new; known false when the
	// runner cannot say. nil is never done.
	Ended func(node, handle string) (done, known bool)
	// Changed is told the account whose login moved, and the login as that move left it; calls may arrive out of order (Login.Seq).
	Changed func(account string, login Login)
	// Log is told each login's end in one line; nil logs nothing.
	Log func(format string, args ...any)

	mu      sync.Mutex
	byID    map[string]*run
	byAcct  map[string]*run
	closing bool
	seq     uint64
}

type run struct {
	id, account, node, handle string
	state, reason             string
	stop                      func() // closes the window; nil for a runner's, which is closed through the host
	quit                      chan struct{}
}

func (r *run) active() bool { return r.state == Waiting }

// Start opens the account's login on node ("" is this machine) and answers it with its window.
func (m *Manager) Start(account, node string) (Login, error) {
	if paths.AccountKey(m.Home, account) == "" { // its folder is its row's: a login cannot make one
		return Login{}, &Refusal{"no account " + account + ": add it first"}
	}
	vendor := team.AccountVendor(m.Home, account)
	if err := team.CheckVendor(vendor); err != nil {
		return Login{}, &Refusal{err.Error()}
	}
	if node == m.Self {
		node = ""
	}
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return Login{}, &Refusal{"the daemon is stopping"}
	}
	if cur := m.byAcct[account]; cur != nil && cur.active() {
		m.mu.Unlock()
		return Login{}, &Refusal{account + " is already logging in"}
	}
	r := &run{id: newID(), account: account, node: node, state: Waiting, quit: make(chan struct{})}
	if m.byID == nil {
		m.byID, m.byAcct = map[string]*run{}, map[string]*run{}
	}
	m.byID[r.id], m.byAcct[account] = r, r
	m.mu.Unlock()

	if err := m.open(r, vendor); err != nil {
		m.mu.Lock()
		delete(m.byID, r.id)
		if m.byAcct[account] == r {
			delete(m.byAcct, account)
		}
		m.mu.Unlock()
		return Login{}, err
	}
	m.mu.Lock()
	if !r.active() { // ended (the daemon is stopping, or a cancel) while its window opened: nothing else closes it now
		m.mu.Unlock()
		m.close(r)
		return Login{}, &Refusal{"the login was cancelled as it opened"}
	}
	moved := m.moved(r)
	m.mu.Unlock()
	m.changed(account, moved)
	moved.Seq = 0
	return moved, nil
}

func (m *Manager) open(r *run, vendor string) error {
	title := "Log in " + r.account
	if r.node == "" {
		dir, err := team.AccountConfigDir(m.Home, r.account)
		if err != nil {
			return &Refusal{err.Error()}
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return &Refusal{"the account's config folder cannot be made"}
		}
		h, stop, why := m.Local.Open(vendor, dir, title, "login:"+r.id, func(done bool) { m.endedHere(r, done) })
		if h == "" {
			return &Refusal{"no login window was opened: " + why}
		}
		m.mu.Lock()
		r.handle, r.stop = h, stop
		m.mu.Unlock()
		return nil
	}
	if m.Remote == nil {
		return &Refusal{"there are no runners to log in on"}
	}
	h, err := m.Remote(r.node, r.account, vendor)
	if err != nil {
		var no *Refusal
		if errors.As(err, &no) {
			return no
		}
		return &Refusal{"no login window was opened: " + err.Error()}
	}
	m.mu.Lock()
	r.handle = h
	m.mu.Unlock()
	go m.watchRemote(r)
	return nil
}

// watchRemote ends a runner's login when its window is gone, as the runner says it ended: the runner closes it once the credential
// there is new, after a heartbeat. The runner closes it itself after MaxRun; this side waits a little longer before it closes it too.
func (m *Manager) watchRemote(r *run) {
	every := m.Local.Every
	if every <= 0 {
		every = Every
	}
	most := m.Local.Max
	if most <= 0 {
		most = MaxRun
	}
	tick := time.NewTicker(every)
	defer tick.Stop()
	deadline := time.After(most + time.Minute)
	for {
		select {
		case <-r.quit:
			return
		case <-deadline:
			m.ended(r, false, "")
			m.Local.Host.CloseTerminal(r.handle, true)
			return
		case <-tick.C:
		}
		if Gone(m.Local.Host, r.handle) {
			done := false
			if m.Ended != nil {
				done, _ = m.Ended(r.node, r.handle)
			}
			m.ended(r, done, "")
			return
		}
	}
}

// endedHere settles a login on this machine: one logged in to an account other than the one recorded for it failed.
func (m *Manager) endedHere(r *run, done bool) {
	accts := team.Accounts{Home: m.Home}
	accts.CredentialChanged(r.account)
	if why := accts.WrongLogin(r.account); done && why != "" {
		m.ended(r, false, why)
		return
	}
	m.ended(r, done, "")
}

// ended settles the login as done or failed unless it has ended already.
func (m *Manager) ended(r *run, done bool, reason string) {
	state := Done
	if !done {
		state = Failed
		if reason == "" {
			reason = "the login window closed before the login was finished"
		}
	}
	m.end(r, state, reason)
}

func (m *Manager) end(r *run, state, reason string) bool {
	m.mu.Lock()
	first := r.active()
	var moved Login
	if first {
		r.state, r.reason = state, reason
		close(r.quit)
		moved = m.moved(r)
	}
	m.mu.Unlock()
	if !first {
		return false
	}
	m.changed(r.account, moved)
	if m.Log != nil {
		if reason != "" {
			m.Log("  login: %s ended %s - %s", r.account, state, reason)
		} else {
			m.Log("  login: %s ended %s", r.account, state)
		}
	}
	return true
}

// moved is the login as the move just made left it, numbered after every move before it. The caller holds m.mu.
func (m *Manager) moved(r *run) Login {
	m.seq++
	return Login{ID: r.id, State: r.state, Machine: r.node, Terminal: r.terminal(), Reason: r.reason, Seq: m.seq}
}

func (r *run) terminal() string {
	if r.active() {
		return r.handle
	}
	return ""
}

func (m *Manager) changed(account string, l Login) {
	if m.Changed != nil {
		m.Changed(account, l)
	}
}

// Cancel ends the login and closes its window. A login that already ended is left as it is.
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	r := m.byID[id]
	m.mu.Unlock()
	if r == nil {
		return ErrUnknown
	}
	if m.end(r, Cancelled, "") {
		m.close(r)
	}
	return nil
}

func (m *Manager) close(r *run) {
	m.mu.Lock()
	stop, handle := r.stop, r.handle
	m.mu.Unlock()
	if stop != nil {
		stop()
		return
	}
	if handle != "" {
		m.Local.Host.CloseTerminal(handle, true)
	}
}

// Of is the account's latest login, nil when none was started.
func (m *Manager) Of(account string) *Login {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byAcct[account]
	if r == nil {
		return nil
	}
	return &Login{ID: r.id, State: r.state, Machine: r.node, Terminal: r.terminal(), Reason: r.reason}
}

// ByID is the login with that id.
func (m *Manager) ByID(id string) (Login, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID[id]
	if r == nil {
		return Login{}, false
	}
	return Login{ID: r.id, State: r.state, Machine: r.node, Terminal: r.terminal(), Reason: r.reason}, true
}

// Close cancels every login still open and closes its window: a daemon restart ends the logins it started.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closing = true
	var live []*run
	for _, r := range m.byID {
		if r.active() {
			live = append(live, r)
		}
	}
	m.mu.Unlock()
	for _, r := range live {
		if m.end(r, Cancelled, "") {
			m.close(r)
		}
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "login_" + hex.EncodeToString(b)
}

// FolderOn is the config folder a runner logs account in on: its named folder when there is one (Log in again), else a new one under
// accounts/.unregistered/, which its heartbeat counts once it holds a login.
func FolderOn(home, account, vendor string) string {
	return filepath.Join(paths.AccountDir(home, account), team.ConfigDirName(vendor))
}
