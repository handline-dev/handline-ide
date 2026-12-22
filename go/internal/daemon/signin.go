package daemon

import (
	"cmp"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/protocol/rpc"
)

// signIn is a sign-in at the account server in progress on this master: a device code the person approves on any screen, polled here.
type signIn struct {
	mu      sync.Mutex
	pending *pendingSignIn
	err     string
	changed chan struct{} // closed and made again whenever the state moves
}

type pendingSignIn struct {
	code    accountsrv.DeviceCode
	expires time.Time
	done    chan struct{}
}

// clearPending stops the current poller. The caller holds mu.
func (s *signIn) clearPending() {
	if s.pending != nil {
		close(s.pending.done)
		s.pending = nil
	}
}

func (s *signIn) moved() {
	if s.changed != nil {
		close(s.changed)
	}
	s.changed = make(chan struct{})
}

// maxSignInWait bounds signin.status's wait_s.
const maxSignInWait = 120

// registerSignIn adds the owner's sign-in at the account server, which the first device elsewhere needs.
func (d *Daemon) registerSignIn(s *rpc.Server) {
	s.Register("signin.status", rpc.Method{Waits: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		wait := int64(0)
		if v, has := p["wait_s"]; has {
			n, ok := rpc.AsInt(v)
			if !ok || n < 0 || n > maxSignInWait {
				return nil, rpc.BadRequestError("wait_s is a whole number of seconds from 0 to 120", "wait_s", rpc.InvalidParams)
			}
			wait = n
		}
		st, changed := d.signInStatus()
		if wait == 0 {
			return st, nil
		}
		t := time.NewTimer(time.Duration(wait) * time.Second)
		defer t.Stop()
		select {
		case <-changed:
		case <-t.C:
		case <-c.Done():
		}
		st, _ = d.signInStatus()
		return st, nil
	}})
	s.Register("signin.start", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		code, _ := p["code"].(string)
		verifier, _ := p["code_verifier"].(string)
		return d.startSignIn(code, verifier)
	}})
	s.Register("signin.cancel", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		d.signin.mu.Lock()
		defer d.signin.mu.Unlock()
		cancelled := d.signin.pending != nil
		if cancelled {
			d.signin.clearPending()
			d.signin.err = ""
			d.signin.moved()
		}
		return map[string]any{"accepted": cancelled}, nil
	}})
	s.Register("signin.out", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if k, ok := accountsrv.Load(d.cfg.Home); ok {
			if err := accountsrv.New(k.Server).RemoveDevice(k.Key, k.Device); err != nil {
				d.cfg.Log("sign-in: this machine was not removed at the account server: %v", err)
			}
		}
		if err := accountsrv.Forget(d.cfg.Home); err != nil {
			return nil, err
		}
		if d.net != nil {
			d.net.stopRelay()
		}
		d.signin.mu.Lock()
		d.signin.clearPending()
		d.signin.err = ""
		d.signin.moved()
		d.signin.mu.Unlock()
		d.peopleAccountChanged()
		return map[string]any{"accepted": true}, nil
	}})
}

// signInStatus is what signin.status answers, and the channel closed at its next change.
func (d *Daemon) signInStatus() (map[string]any, <-chan struct{}) {
	d.signin.mu.Lock()
	defer d.signin.mu.Unlock()
	if d.signin.changed == nil {
		d.signin.moved()
	}
	st := map[string]any{"signed_in": false, "email": nil, "owner": false, "pending": nil, "error": nil}
	if k, ok := accountsrv.Load(d.cfg.Home); ok {
		st["signed_in"], st["owner"] = true, k.Owner
		if k.Email != "" {
			st["email"] = k.Email
		}
	}
	if p := d.signin.pending; p != nil && time.Now().Before(p.expires) {
		st["pending"] = map[string]any{"user_code": p.code.UserCode, "verify_url": cmp.Or(p.code.VerifyURL, p.code.VerifyURI),
			"expires_at": p.expires.UTC().Format("2006-01-02T15:04:05Z")}
	}
	if d.signin.err != "" {
		st["error"] = d.signin.err
	}
	return st, d.signin.changed
}

// accountServer is where a sign-in goes: the daemon's AccountServer, else $HANDLINE_ACCOUNT_SERVER (a staging server), else Handline's.
func (d *Daemon) accountServer() string {
	return cmp.Or(d.cfg.AccountServer, os.Getenv("HANDLINE_ACCOUNT_SERVER"), accountsrv.Production)
}

// startSignIn signs this master in: with code, the one-time code a browser sign-in gave the app, and verifier, the PKCE verifier that
// sign-in started with, at once; without, a device code the
// person approves on any screen, polled until approved, refused or expired. A device code in progress is answered again.
func (d *Daemon) startSignIn(code, verifier string) (any, error) {
	key, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil {
		return nil, err
	}
	pub := relay.EncodeKey(key.Public)
	c := accountsrv.New(d.accountServer())
	if code != "" {
		g, err := c.FinishSignIn(code, verifier, "desktop", pub, "")
		if err != nil {
			return nil, rpc.Refused("the sign-in did not finish: "+err.Error(), "signin", "")
		}
		d.signin.mu.Lock()
		err = d.keepGrant(g)
		if err == nil {
			d.signin.err = ""
			d.signin.moved()
		}
		d.signin.mu.Unlock()
		if err != nil {
			return nil, err
		}
		d.peopleAccountChanged()
		d.wakeInvites()
		st, _ := d.signInStatus()
		return st, nil
	}
	d.signin.mu.Lock()
	if pending := d.signin.pending; pending != nil && time.Now().Before(pending.expires) {
		d.signin.mu.Unlock()
		st, _ := d.signInStatus()
		return st, nil
	}
	d.signin.mu.Unlock()
	dc, err := c.StartSignIn("desktop")
	if err != nil {
		return nil, rpc.Refused("the account server did not start a sign-in: "+err.Error(), "signin", "")
	}
	d.signin.mu.Lock()
	if pending := d.signin.pending; pending == nil || !time.Now().Before(pending.expires) {
		d.signin.clearPending()
		pending = &pendingSignIn{
			code:    dc,
			expires: time.Now().Add(time.Duration(cmp.Or(dc.ExpiresIn, 900)) * time.Second),
			done:    make(chan struct{}),
		}
		d.signin.pending, d.signin.err = pending, ""
		d.signin.moved()
		go d.pollSignIn(c, pending, pub)
	}
	d.signin.mu.Unlock()
	st, _ := d.signInStatus()
	return st, nil
}

// pollSignIn asks the account server every interval whether the person approved dc, and keeps the grant once they did. A poll the
// server did not answer is asked again until dc expires.
func (d *Daemon) pollSignIn(c *accountsrv.Client, pending *pendingSignIn, pub string) {
	every := time.Duration(cmp.Or(pending.code.Interval, 5)) * time.Second
	timer := time.NewTimer(every)
	defer timer.Stop()
	for {
		select {
		case <-pending.done:
			return
		case <-timer.C:
		}
		select {
		case <-pending.done:
			return
		default:
		}
		g, err := c.PollSignIn(pending.code.DeviceCode, "desktop", pub, "")
		slowDown := accountsrv.Is(err, "slow_down")
		if slowDown {
			every += 5 * time.Second
		}
		if err != nil && (slowDown || accountsrv.Is(err, "authorization_pending") || !accountsrv.Refused(err) && time.Now().Before(pending.expires)) {
			timer.Reset(every)
			continue
		}
		// Make checking the attempt and keeping its grant atomic with cancellation.
		d.signin.mu.Lock()
		if d.signin.pending != pending {
			d.signin.mu.Unlock()
			return // the attempt ended while its poll was in flight
		}
		if err == nil {
			err = d.keepGrant(g)
		}
		d.signin.clearPending()
		if err != nil {
			d.signin.err = err.Error()
		}
		d.signin.moved()
		d.signin.mu.Unlock()
		if err == nil {
			d.peopleAccountChanged()
			d.wakeInvites()
		}
		return
	}
}

// keepGrant keeps a finished sign-in and opens the relay door. The caller holds signin.mu.
func (d *Daemon) keepGrant(g accountsrv.Grant) error {
	k := accountsrv.Kept{Server: d.accountServer(), Cluster: g.Cluster, Device: g.Device.ID, Key: g.Device.Key, Owner: g.Device.Owner,
		Email: g.Account.Email, Provider: accountsrv.KnownProvider(g.Account.Provider), Own: true}
	if err := accountsrv.Save(d.cfg.Home, k); err != nil {
		return err
	}
	d.cfg.Log("sign-in: this main computer is signed in at %s", k.Server)
	if d.net != nil {
		d.net.stopRelay() // a door of an earlier grant
		d.net.startRelay()
	}
	return nil
}

// peopleAccountChanged refreshes the Handline accounts shown on People.
func (d *Daemon) peopleAccountChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "people", Type: "people.changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: people.changed: %v", err)
	}
}
