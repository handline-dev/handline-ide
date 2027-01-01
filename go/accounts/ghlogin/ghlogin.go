// Package ghlogin connects a person's GitHub on this machine: gh's own device login, run with no terminal in a new config folder of
// theirs, the token kept by gh in that folder (--insecure-storage), never in the keychain every config folder shares. The daemon hands
// on the device page and the one-time code gh prints, and keeps only what gh api user answers (github.Who); it never reads the token.
package ghlogin

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/kit/textsafe"
)

// The states of a login.
const (
	Waiting   = "waiting"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

const (
	// URLWait is how long gh has to print its page and code.
	URLWait = 20 * time.Second
	// MaxRun is how long a login may wait for the person: GitHub's device code lasts 15 minutes.
	MaxRun = 15 * time.Minute
)

// Login is a GitHub login as the methods answer it.
type Login struct {
	ID, Person, State string
	// URL is the device page and Code the one-time code to type there, while it waits; never logged or kept.
	URL, Code string
	// Reason is why it failed, one plain line.
	Reason string
	// Account is the GitHub login connected, once done.
	Account string
	// Machine is the node the login runs on, "" for this machine.
	Machine string
}

// Refusal is why a login was not started.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

// ErrUnknown is a login id this daemon never issued.
var ErrUnknown = errors.New("no such login")

// Manager runs the logins, one per person at a time.
type Manager struct {
	Home string
	// GH is the gh command; "" finds gh on the PATH.
	GH string
	// Changed is told the person whose login moved; nil tells no one.
	Changed func(person string)
	// CheckChanged tells readers that a connection's verified state or public account changed.
	CheckChanged func(person string)
	// Connected is told a login that ended done: the person and the node it ran on ("" for this machine); nil tells no one.
	Connected func(person, machine string)
	// Log is told each login's end in one line, never its page or code; nil logs nothing.
	Log func(format string, args ...any)
	// Self is this machine's node id; Remote runs the logins asked for on another machine (nil refuses them), asked how each is
	// every Every (0 for Every).
	Self   string
	Remote Remote
	Every  time.Duration

	mu       sync.Mutex
	byID     map[string]*run
	byPerson map[string]*run
	dropping map[string]bool
	closing  bool
	checkRun sync.Mutex
	checkMu  sync.Mutex
	checks   map[string]checked
}

type run struct {
	Login
	remoteID string // its id on its machine, for a login on another
	ctx      context.Context
	cancel   context.CancelFunc
	ended    chan struct{}
}

// Start begins a login of person's GitHub and answers it once gh printed its page and code.
func (m *Manager) Start(person string) (Login, error) {
	return m.StartWithID(person, NewID())
}

// StartWithID runs a local login under the identity chosen by the main computer.
func (m *Manager) StartWithID(person, id string) (Login, error) {
	if id == "" {
		return Login{}, &Refusal{"the login has no identity"}
	}
	bin := m.GH
	if bin == "" {
		var err error
		if bin, err = exec.LookPath("gh"); err != nil {
			return Login{}, &Refusal{"gh is not installed where the daemon runs: install it with the Install button, then connect GitHub again"}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), MaxRun)
	r := &run{Login: Login{ID: id, Person: person, State: Waiting}, ctx: ctx, cancel: cancel, ended: make(chan struct{})}
	prev, err := m.register(r)
	if err != nil {
		cancel()
		return Login{}, err
	}
	if prev != nil {
		<-prev.ended // its folder is the one this login fills: gone before it is made again
	}
	dir, err := github.Pending(m.Home, person)
	if err != nil {
		m.unstarted(r, "the login's folder cannot be made")
		return Login{}, &Refusal{"the login's folder cannot be made"}
	}
	cmd := exec.CommandContext(ctx, bin, "auth", "login", "--hostname", "github.com", "--git-protocol", "https", "--insecure-storage",
		"--web", "--clipboard=false", "--expiring=false", "--skip-ssh-key", "--scopes", "workflow")
	cmd.Env = env(dir)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	out, err := cmd.StderrPipe() // gh prints its page and code on stderr when no terminal is attached
	if err == nil {
		cmd.Stdout = cmd.Stderr
		err = cmd.Start()
	}
	if err != nil {
		_ = os.RemoveAll(dir)
		m.unstarted(r, "the login could not be started")
		return Login{}, &Refusal{"the login could not be started"}
	}
	said := make(chan printed, 1)
	go read(out, said)
	go m.finish(r, cmd, bin, dir)
	select {
	case p := <-said:
		m.mu.Lock()
		waiting := r.State == Waiting
		if waiting {
			r.URL, r.Code = p.url, p.code
		}
		l, why := r.Login, r.Reason
		m.mu.Unlock()
		if !waiting {
			if why == "" {
				why = "the login ended before it could be answered"
			}
			return Login{}, &Refusal{why}
		}
		m.changed(person)
		return l, nil
	case <-r.ended:
		if l, _ := m.ByID(r.ID); l.State == Done { // authorized so fast gh ended before it was answered
			return l, nil
		}
		return Login{}, &Refusal{m.reasonOf(r, "the login ended without giving a code")}
	case <-time.After(URLWait):
		m.end(r, Failed, "the login gave no code within 20 seconds")
		cancel()
		return Login{}, &Refusal{"the login gave no code within 20 seconds"}
	}
}

// env is the whole environment gh gets: the path, the home, the user, and the folder; it opens no browser on this machine.
func env(dir string) []string {
	e := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GH_CONFIG_DIR=" + dir, "GH_BROWSER=true", "NO_COLOR=1"}
	if u := os.Getenv("USER"); u != "" {
		e = append(e, "USER="+u, "LOGNAME="+u)
	}
	return e
}

// printed is the device page and the one-time code gh printed.
type printed struct{ url, code string }

var codeRe = regexp.MustCompile(`one-time code: ([A-Z0-9]{4}-[A-Z0-9]{4})\b`)

// read sends the page and code once both were printed, and reads the rest out unread.
func read(r io.Reader, said chan<- printed) {
	sc := bufio.NewScanner(r)
	var p printed
	sent := false
	for sc.Scan() {
		if sent {
			continue
		}
		line := sc.Text()
		if m := codeRe.FindStringSubmatch(line); m != nil {
			p.code = m[1]
		}
		for _, w := range strings.Fields(line) {
			if p.url == "" && strings.HasPrefix(w, "https://") && !textsafe.HasUnsafe(w) {
				p.url = w
			}
		}
		if p.url != "" && p.code != "" {
			said <- p
			sent = true
		}
	}
	_, _ = io.Copy(io.Discard, r)
}

// finish waits for gh, and keeps the folder as the person's connection when the login is done: the account is what gh api user says.
// A login cancelled meanwhile, its person removed say, keeps nothing.
func (m *Manager) finish(r *run, cmd *exec.Cmd, bin, dir string) {
	defer close(r.ended)
	defer r.cancel()
	err := cmd.Wait()
	switch {
	case err != nil:
		m.end(r, Failed, "the GitHub login did not finish")
	default:
		w, werr := whoami(r.ctx, bin, dir)
		if _, valid := github.ConnNumber(r.ID); valid {
			w.Conn = r.ID
		}
		kept := false
		if werr == nil {
			m.mu.Lock() // kept and done in one step, so a cancel comes before both or after both
			if r.State == Waiting {
				if werr = github.Keep(m.Home, r.Person, dir, w); werr == nil {
					r.State, r.Account, r.URL, r.Code, kept = Done, w.Login, "", "", true
				}
			}
			m.mu.Unlock()
		}
		switch {
		case kept:
			m.log("github: the login of %s ended done", r.Person)
			m.connected(r.Person, "")
			m.changed(r.Person)
		case werr != nil:
			m.log("github: the account of %s's login was not kept: %v", r.Person, werr)
			m.end(r, Failed, "GitHub did not say which account logged in")
		}
	}
	_ = os.RemoveAll(dir) // a kept folder was emptied already
}

// whoami is the account gh in folder dir is logged in as.
func whoami(ctx context.Context, bin, dir string) (github.Who, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := accountCommand(ctx, bin, "api", "user", "--jq", "{id: .id, login: .login, name: (.name // \"\")}")
	cmd.Env = env(dir)
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		return github.Who{}, fmt.Errorf("gh api user: %w", err)
	}
	var w github.Who
	return w, json.Unmarshal(b, &w)
}

func (m *Manager) log(format string, args ...any) {
	if m.Log != nil {
		m.Log(format, args...)
	}
}

// unstarted ends r, whose gh never started, as failed for why.
func (m *Manager) unstarted(r *run, why string) {
	r.cancel()
	m.end(r, Failed, why)
	close(r.ended)
}

// register keeps r as its person's login, and answers the one it follows; refused while the daemon stops or the person is logging in
// already.
func (m *Manager) register(r *run) (*run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return nil, &Refusal{"the daemon is stopping"}
	}
	if m.byID[r.ID] != nil {
		return nil, &Refusal{"that GitHub login identity is already in use"}
	}
	if m.dropping[r.Person] {
		return nil, &Refusal{"the GitHub connection is being disconnected"}
	}
	prev := m.byPerson[r.Person]
	if prev != nil && prev.State == Waiting {
		return nil, &Refusal{"a GitHub login of " + r.Person + " is waiting already"}
	}
	if m.byID == nil {
		m.byID, m.byPerson = map[string]*run{}, map[string]*run{}
	}
	m.byID[r.ID], m.byPerson[r.Person] = r, r
	return prev, nil
}

// end moves a waiting login to state, once.
func (m *Manager) end(r *run, state, reason string) {
	m.mu.Lock()
	if r.State != Waiting {
		m.mu.Unlock()
		return
	}
	r.State, r.Reason, r.URL, r.Code = state, reason, "", ""
	m.mu.Unlock()
	m.log("github: the login of %s ended %s %s", r.Person, state, reason)
	m.changed(r.Person)
}

func (m *Manager) reasonOf(r *run, or string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.Reason != "" {
		return r.Reason
	}
	return or
}

func (m *Manager) connected(person, machine string) {
	if m.Connected != nil {
		m.Connected(person, machine)
	}
}

func (m *Manager) changed(person string) {
	if m.Changed != nil {
		m.Changed(person)
	}
}

// Cancel stops a login; one that ended is left as it is.
func (m *Manager) Cancel(id string) error {
	_, err := m.CancelResult(id)
	return err
}

// CancelResult asks the remote device first so a login that already finished remains connected.
func (m *Manager) CancelResult(id string) (string, error) {
	m.mu.Lock()
	r := m.byID[id]
	if r != nil && r.State != Waiting {
		state := r.State
		m.mu.Unlock()
		return state, nil
	}
	var node, person, remoteID string
	if r != nil {
		node, person, remoteID = r.Machine, r.Person, r.remoteID
	}
	m.mu.Unlock()
	if r == nil {
		return "", ErrUnknown
	}
	if node != "" && remoteID != "" && m.Remote != nil {
		state, err := m.Remote.Cancel(node, person, remoteID)
		if err == nil && state == Done {
			m.mu.Lock()
			if r.State == Waiting {
				r.State, r.URL, r.Code = Done, "", ""
			}
			m.mu.Unlock()
			r.cancel()
			m.changed(person)
			return Done, nil
		}
	}
	m.end(r, Cancelled, "")
	r.cancel()
	m.mu.Lock()
	state := r.State
	m.mu.Unlock()
	return state, nil
}

// CancelOf stops person's login, if one waits: a removed person's, which must keep nothing.
func (m *Manager) CancelOf(person string) {
	m.mu.Lock()
	r := m.byPerson[person]
	m.mu.Unlock()
	if r != nil {
		_ = m.CancelAndWait(r.ID)
	}
}

// CancelAndWait leaves the pending folder free before a connection is dropped or replaced.
func (m *Manager) CancelAndWait(id string) error {
	m.mu.Lock()
	r := m.byID[id]
	m.mu.Unlock()
	if r == nil {
		return ErrUnknown
	}
	if err := m.Cancel(id); err != nil {
		return err
	}
	<-r.ended
	return nil
}

// ByID is login id as it is now.
func (m *Manager) ByID(id string) (Login, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID[id]
	if r == nil {
		return Login{}, false
	}
	return r.Login, true
}

// Of is person's latest login, without its page and code; nil when they started none since the daemon started.
func (m *Manager) Of(person string) *Login {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byPerson[person]
	if r == nil {
		return nil
	}
	l := r.Login
	l.URL, l.Code = "", ""
	return &l
}

// Close stops every waiting login, refuses new ones, and returns once every gh it started has ended.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closing = true
	runs := slices.Collect(maps.Values(m.byID))
	m.mu.Unlock()
	for _, r := range runs {
		_ = m.Cancel(r.ID)
		<-r.ended
	}
}

func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "ghlogin_" + hex.EncodeToString(b)
}
