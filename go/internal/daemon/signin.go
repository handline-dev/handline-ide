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
	pending *accountsrv.DeviceCode
	expires time.Time
	err     string
	changed chan struct{} // closed and made again whenever the state moves
}

func (s *signIn) moved() {
	if s.changed != nil {
		close(s.changed)
	}
	s.changed = make(chan struct{})
}

// maxSignInWait bounds signin.status's wait_s.
const maxSignInWait = 120

// registerSignIn adds the owner's sign-in at the account server, which the first device elsewhere needs: signin.status, signin.start
// and signin.out.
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
		d.signin.pending, d.signin.err = nil, ""
		d.signin.moved()
		d.signin.mu.Unlock()
		d.mainAccountChanged()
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
	if p := d.signin.pending; p != nil && time.Now().Before(d.signin.expires) {
		st["pending"] = map[string]any{"user_code": p.UserCode, "verify_url": cmp.Or(p.VerifyURL, p.VerifyURI),
			"expires_at": d.signin.expires.UTC().Format("2006-01-02T15:04:05Z")}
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
		if err := d.keepGrant(g); err != nil {
			return nil, err
		}
		st, _ := d.signInStatus()
		return st, nil
	}
	d.signin.mu.Lock()
	if d.signin.pending != nil && time.Now().Before(d.signin.expires) {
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
	d.signin.pending, d.signin.err = &dc, ""
	d.signin.expires = time.Now().Add(time.Duration(cmp.Or(dc.ExpiresIn, 900)) * time.Second)
	d.signin.moved()
	d.signin.mu.Unlock()
	go d.pollSignIn(c, dc, pub)
	st, _ := d.signInStatus()
	return st, nil
}

// pollSignIn asks the account server every interval whether the person approved dc, and keeps the grant once they did. A poll the
// server did not answer is asked again until dc expires.
func (d *Daemon) pollSignIn(c *accountsrv.Client, dc accountsrv.DeviceCode, pub string) {
	every := time.Duration(cmp.Or(dc.Interval, 5)) * time.Second
	d.signin.mu.Lock()
	expires := d.signin.expires
	d.signin.mu.Unlock()
	for {
		time.Sleep(every)
		d.signin.mu.Lock()
		current := d.signin.pending == &dc || d.signin.pending != nil && d.signin.pending.DeviceCode == dc.DeviceCode
		d.signin.mu.Unlock()
		if !current {
			return // signed out, or another sign-in took its place
		}
		g, err := c.PollSignIn(dc.DeviceCode, "desktop", pub, "")
		switch {
		case accountsrv.Is(err, "authorization_pending"):
			continue
		case accountsrv.Is(err, "slow_down"):
			every += 5 * time.Second
			continue
		case err == nil:
			err = d.keepGrant(g)
		case !accountsrv.Refused(err) && time.Now().Before(expires):
			continue
		}
		d.signin.mu.Lock()
		if p := d.signin.pending; err != nil && (p == nil || p.DeviceCode != dc.DeviceCode) {
			d.signin.mu.Unlock()
			return // another sign-in took its place while this one was asked
		}
		d.signin.pending = nil
		if err != nil {
			d.signin.err = err.Error()
		}
		d.signin.moved()
		d.signin.mu.Unlock()
		return
	}
}

// keepGrant keeps a finished sign-in and opens the relay door.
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
	d.signin.mu.Lock()
	d.signin.err = ""
	d.signin.moved()
	d.signin.mu.Unlock()
	d.mainAccountChanged()
	return nil
}

// mainAccountChanged sends people.changed: the owner's own account on their People row came or went with the main computer's sign-in.
func (d *Daemon) mainAccountChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "people", Type: "people.changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: people.changed: %v", err)
	}
}
