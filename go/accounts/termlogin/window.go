// Package termlogin runs an account's login as the vendor's own login command in a terminal window of the machine it logs in on, which
// the person watches and types into from the app. The daemon reads nothing the window shows and types nothing into it: it watches only
// whether the account's credential is new and whether the window is still there, and closes the window when the login has ended.
package termlogin

import (
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/team"
)

const (
	// Every is how often a login window and the credential are looked at.
	Every = 2 * time.Second
	// MaxRun is how long a login window stays open before it is closed.
	MaxRun = 10 * time.Minute
	// Stamp marks a login window as a shell of no agent: the person types into it as into any shell, and no agent's name starts with a dot.
	Stamp = ".login"
)

// Host is what a login needs of a machine's terminal host.
type Host interface {
	CreateRun(cwd, title, agent, tag, command string, keepDone bool) (handle, why string)
	CloseTerminal(handle string, tab bool) (bool, string)
	ListTerminals() map[string]bool
}

// Gone is whether the machine handle is on lists its windows without it: false when it cannot say.
func Gone(h Host, handle string) bool {
	var list map[string]bool
	if t, ok := h.(interface{ TerminalsOf(string) map[string]bool }); ok {
		list = t.TerminalsOf(handle)
	} else {
		list = h.ListTerminals()
	}
	return list != nil && !list[handle]
}

// Command is the line a login window runs: the vendor's login with the account's config folder, then a plain exit so the window closes
// however the login ends.
func Command(vendor, dir string) string {
	argv := team.LoginArgv(vendor)
	words := make([]string, 0, len(argv))
	for _, a := range argv {
		words = append(words, shellQuote(a))
	}
	return team.ConfigDirEnv(vendor) + "=" + shellQuote(dir) + " " + strings.Join(words, " ") + "; exit 0"
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Opener opens login windows on one machine's host and watches them.
type Opener struct {
	Host Host
	// Every and Max are the look interval and the longest a window stays; zero is Every and MaxRun.
	Every, Max time.Duration
	// Grace is how long a window stays after the credential is new, so the CLI finishes writing what it keeps beside it (the account's
	// email); zero is Grace.
	Grace time.Duration
	// Cred is whether the config folder holds a credential (known false when it cannot be told) and when it last changed, never its
	// content; nil is the vendor's own check.
	Cred func(vendor, dir string) (present, known bool, modified *float64)
}

// Grace is how long a login window stays once its credential is new.
const Grace = 3 * time.Second

func (o Opener) cred(vendor, dir string) (bool, bool, *float64) {
	if o.Cred != nil {
		return o.Cred(vendor, dir)
	}
	in, known := team.CredentialPresent(vendor, dir)
	if !in || !known {
		return false, known, nil
	}
	return true, true, team.CredentialModified(vendor, dir)
}

// Open opens the vendor's login for config folder dir in a window titled title, and watches it until the credential is new (done), the
// window is gone or Max has passed. ended is told once, before the window is closed, unless stop came first; stop closes the window and
// ends the watch without telling ended.
func (o Opener) Open(vendor, dir, title, tag string, ended func(done bool)) (handle string, stop func(), why string) {
	was, known, wasAt := o.cred(vendor, dir)
	if !known { // a credential that may be there already counts as new only once its time moves
		was, wasAt = true, team.CredentialModified(vendor, dir)
	}
	handle, why = o.Host.CreateRun(dir, title, Stamp, tag, Command(vendor, dir), false)
	if handle == "" {
		return "", nil, why
	}
	every, most, grace := o.Every, o.Max, o.Grace
	if every <= 0 {
		every = Every
	}
	if most <= 0 {
		most = MaxRun
	}
	if grace <= 0 {
		grace = Grace
	}
	quit := make(chan struct{})
	var once sync.Once
	stop = func() {
		once.Do(func() {
			close(quit)
			o.Host.CloseTerminal(handle, true)
		})
	}
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		deadline := time.After(most)
		for {
			select {
			case <-quit:
				return
			case <-deadline:
				o.finish(handle, quit, &once, ended, false)
				return
			case <-tick.C:
			}
			if in, _, at := o.cred(vendor, dir); in && (!was || newer(at, wasAt)) {
				select {
				case <-quit:
					return
				case <-time.After(grace):
				}
				o.finish(handle, quit, &once, ended, true)
				return
			}
			if Gone(o.Host, handle) {
				o.finish(handle, quit, &once, ended, false)
				return
			}
		}
	}()
	return handle, stop, ""
}

// finish tells ended and closes the window, unless stop came first.
func (o Opener) finish(handle string, quit chan struct{}, once *sync.Once, ended func(bool), done bool) {
	once.Do(func() {
		close(quit)
		ended(done)
		o.Host.CloseTerminal(handle, true)
	})
}

// newer is a credential changed since it was first looked at: one with no time then and one now counts as changed.
func newer(at, was *float64) bool {
	switch {
	case at == nil:
		return false
	case was == nil:
		return true
	}
	return *at != *was
}
