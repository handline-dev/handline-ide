package daemon

import (
	"cmp"
	"sync"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/protocol/rpc"
)

// signIn follows this master's sign-in at the account server. Where it stands is its record (accountsrv); this holds what runs for it.
type signIn struct {
	mu      sync.Mutex
	poll    *devicePoll
	err     string
	changed chan struct{}       // closed and made again whenever the state moves
	seen    accountsrv.Standing // what the apps were last told
}

// devicePoll is the poller of one device code.
type devicePoll struct {
	code string
	done chan struct{}
}

// stopPoll ends the current poller. The caller holds mu.
func (s *signIn) stopPoll() {
	if s.poll != nil {
		close(s.poll.done)
		s.poll = nil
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

// seeSignIn takes where the sign-in stands as what the apps know already. Once per start, before anything reads it.
func (d *Daemon) seeSignIn() {
	d.signin.seen = accountsrv.GrantStanding(d.cfg.Home)
	d.signin.seen.RetryAt = 0
}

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
		cancelled, err := d.cancelSignIn()
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": cancelled}, nil
	}})
	s.Register("signin.out", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if err := d.signOut(); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	}})
}

// cancelSignIn ends the device code waiting for the person; false when none is.
func (d *Daemon) cancelSignIn() (bool, error) {
	d.signin.mu.Lock() // no new code starts between the end of this one and of its poller
	cancelled := false
	var err error
	if at := accountsrv.GrantStanding(d.cfg.Home); at.State == accountsrv.StateWaiting {
		cancelled, err = accountsrv.Abandon(d.cfg.Home, at.Attempt.DeviceCode)
	}
	if cancelled {
		d.signin.stopPoll()
		d.signin.err = ""
	}
	d.signin.mu.Unlock()
	if cancelled {
		d.tellSignIn()
	}
	return cancelled, err
}

// signOut starts the sign-out: the key is used no more from now, and the account server is told once now and again by the removals
// loop until it has nothing left.
func (d *Daemon) signOut() error {
	if _, err := accountsrv.SignOut(d.cfg.Home); err != nil {
		return err
	}
	d.signin.mu.Lock()
	if d.net != nil {
		d.net.stopRelay()
	}
	d.signin.stopPoll()
	d.signin.err = ""
	d.signin.mu.Unlock()
	d.settleSignOut()
	d.wakeRemovals()
	d.tellSignIn()
	return nil
}

// signInStatus is what signin.status answers, and the channel closed at its next change.
func (d *Daemon) signInStatus() (map[string]any, <-chan struct{}) {
	d.signin.mu.Lock()
	defer d.signin.mu.Unlock()
	if d.signin.changed == nil {
		d.signin.moved()
	}
	at := accountsrv.GrantStanding(d.cfg.Home)
	// signed_in is what older apps read: a refused sign-in is still one to them.
	st := map[string]any{"signed_in": at.State == accountsrv.StateSignedIn || at.State == accountsrv.StateRefused, "state": at.State,
		"reason": nil, "email": nil, "provider": nil, "owner": at.Owner, "pending": nil, "error": nil}
	if at.Reason != "" {
		st["reason"] = at.Reason
	}
	if at.Email != "" {
		st["email"] = at.Email
	}
	if at.Provider != "" {
		st["provider"] = at.Provider
	}
	if waitsForPerson(at) {
		st["pending"] = map[string]any{"user_code": at.Attempt.UserCode, "verify_url": at.Attempt.VerifyURL,
			"expires_at": time.Unix(at.Attempt.ExpiresAt, 0).UTC().Format("2006-01-02T15:04:05Z")}
	}
	if d.signin.err != "" {
		st["error"] = d.signin.err
	}
	return st, d.signin.changed
}

// waitsForPerson is whether a device code is still there to approve.
func waitsForPerson(at accountsrv.Standing) bool {
	return at.State == accountsrv.StateWaiting && time.Now().Unix() < at.Attempt.ExpiresAt
}

// accountServer is where a sign-in goes: the daemon's AccountServer, else $HANDLINE_ACCOUNT_SERVER (a staging server), else Handline's.
func (d *Daemon) accountServer() string {
	return cmp.Or(d.cfg.AccountServer, accountsrv.Own())
}

// account is the client of server for calls made with this home's stored sign-in: what the server says of its key moves the sign-in,
// and the removals loop does what follows.
func (d *Daemon) account(server string) *accountsrv.Client {
	return accountsrv.Stored(d.cfg.Home, server, d.wakeRemovals)
}

// signInRefusal is why a new sign-in cannot start, by name.
func signInRefusal(err error) error {
	switch {
	case accountsrv.Is(err, accountsrv.ErrSuspended.Code):
		return rpc.Refused("suspended: this Handline account is suspended", "signin", "")
	case accountsrv.Is(err, accountsrv.ErrSigningOut.Code):
		return rpc.Refused("signing_out: the last sign-out has not reached the account server yet", "signin", "")
	}
	return err
}

// startSignIn signs this master in: with code, the one-time code a browser sign-in gave the app, and verifier, the PKCE verifier that
// sign-in started with, at once; without, a device code the
// person approves on any screen, polled until approved, refused or expired. A device code in progress is answered again, and a master
// signed in already starts none.
func (d *Daemon) startSignIn(code, verifier string) (any, error) {
	if code == "" {
		if at := accountsrv.GrantStanding(d.cfg.Home); at.State == accountsrv.StateSignedIn || waitsForPerson(at) {
			st, _ := d.signInStatus()
			return st, nil
		}
	}
	if err := accountsrv.MaySignIn(d.cfg.Home); err != nil { // before the code is spent, or one is asked for
		return nil, signInRefusal(err)
	}
	if code == "" {
		return d.startDeviceSignIn()
	}
	key, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil {
		return nil, err
	}
	server := d.accountServer()
	g, err := accountsrv.New(server).FinishSignIn(code, verifier, "desktop", relay.EncodeKey(key.Public), "")
	if err != nil {
		return nil, rpc.Refused("the sign-in did not finish: "+err.Error(), "signin", "")
	}
	d.signin.mu.Lock()
	err = accountsrv.Redeem(d.cfg.Home, grantOf(server, g))
	if err == nil {
		d.signin.stopPoll()
		d.signin.err = ""
		d.signedIn(server)
	}
	d.signin.mu.Unlock()
	if err != nil {
		return nil, signInRefusal(err)
	}
	d.tellSignIn()
	d.wakeInvites()
	st, _ := d.signInStatus()
	return st, nil
}

func (d *Daemon) startDeviceSignIn() (any, error) {
	server := d.accountServer()
	dc, err := accountsrv.New(server).StartSignIn("desktop")
	if err != nil {
		return nil, rpc.Refused("the account server did not start a sign-in: "+err.Error(), "signin", "")
	}
	d.signin.mu.Lock()
	_, err = accountsrv.Wait(d.cfg.Home, accountsrv.Attempt{Server: server, DeviceCode: dc.DeviceCode, UserCode: dc.UserCode,
		VerifyURL: cmp.Or(dc.VerifyURL, dc.VerifyURI), Interval: dc.Interval,
		ExpiresAt: time.Now().Add(time.Duration(cmp.Or(dc.ExpiresIn, 900)) * time.Second).Unix()})
	if err == nil {
		d.signin.err = ""
		d.followDeviceCode()
	}
	d.signin.mu.Unlock()
	if err != nil {
		return nil, signInRefusal(err)
	}
	d.tellSignIn()
	st, _ := d.signInStatus()
	return st, nil
}

func grantOf(server string, g accountsrv.Grant) accountsrv.Kept {
	return accountsrv.Kept{Server: server, Cluster: g.Cluster, Device: g.Device.ID, Key: g.Device.Key, Owner: g.Device.Owner,
		Email: g.Account.Email, Provider: accountsrv.KnownProvider(g.Account.Provider), Own: true}
}

// signedIn opens the relay door of a new grant at server.
func (d *Daemon) signedIn(server string) {
	d.cfg.Log("sign-in: this main computer is signed in at %s", server)
	if d.net != nil {
		d.net.stopRelay() // a door of an earlier grant
		d.net.startRelay()
	}
}

// peopleAccountChanged refreshes the Handline accounts shown on People.
func (d *Daemon) peopleAccountChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "people", Type: "people.changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: people.changed: %v", err)
	}
}
