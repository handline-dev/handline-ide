package daemon

import (
	"cmp"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
)

// What runs for a sign-in between the calls about it: its device code's poll, and what the removals loop does for it.

// followDeviceCode runs the poller of the device code the record waits on, and stops one whose attempt is over. The caller holds
// signin.mu.
func (d *Daemon) followDeviceCode() {
	at := accountsrv.GrantStanding(d.cfg.Home)
	if d.signin.poll != nil && (at.State != accountsrv.StateWaiting || d.signin.poll.code != at.Attempt.DeviceCode) {
		d.signin.stopPoll()
	}
	if d.signin.poll == nil && waitsForPerson(at) {
		d.signin.poll = &devicePoll{code: at.Attempt.DeviceCode, done: make(chan struct{})}
		go d.pollSignIn(at.Attempt, d.signin.poll)
	}
}

// pollSignIn asks the account server every interval whether the person approved attempt, and keeps the grant once they did. A poll
// the server did not answer is asked again until the code expires.
func (d *Daemon) pollSignIn(attempt accountsrv.Attempt, poll *devicePoll) {
	key, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil { // no key to sign in with: the attempt ends and says why
		d.finishDeviceSignIn(attempt, poll, accountsrv.Grant{}, err)
		return
	}
	c := accountsrv.New(attempt.Server)
	every := time.Duration(cmp.Or(attempt.Interval, 5)) * time.Second
	timer := time.NewTimer(every)
	defer timer.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-poll.done:
			return
		case <-timer.C:
		}
		select {
		case <-poll.done:
			return
		default:
		}
		g, err := c.PollSignIn(attempt.DeviceCode, "desktop", relay.EncodeKey(key.Public), "")
		slowDown := accountsrv.Is(err, "slow_down")
		if slowDown {
			every += 5 * time.Second
		}
		expired := time.Now().Unix() >= attempt.ExpiresAt
		if err != nil && (slowDown || accountsrv.Is(err, "authorization_pending") || !accountsrv.Refused(err) && !expired) {
			timer.Reset(every)
			continue
		}
		d.finishDeviceSignIn(attempt, poll, g, err)
		return
	}
}

// finishDeviceSignIn ends the attempt with what its last poll answered. An attempt over meanwhile keeps nothing.
func (d *Daemon) finishDeviceSignIn(attempt accountsrv.Attempt, poll *devicePoll, g accountsrv.Grant, answer error) {
	d.signin.mu.Lock()
	if d.signin.poll != poll {
		d.signin.mu.Unlock()
		return // the attempt ended while its poll was in flight
	}
	d.signin.poll = nil
	approved := false
	var err error
	if answer == nil {
		if approved, err = accountsrv.Approve(d.cfg.Home, attempt.DeviceCode, grantOf(attempt.Server, g)); approved {
			d.signedIn(attempt.Server)
		}
	} else {
		_, err = accountsrv.Abandon(d.cfg.Home, attempt.DeviceCode)
	}
	if err = errors.Join(answer, err); err != nil {
		d.signin.err = err.Error()
	}
	d.signin.mu.Unlock()
	d.tellSignIn()
	if approved {
		d.wakeInvites()
	}
}

// settleSignIn does what the kept sign-in still waits for, also after a restart: its device code's poll, the sign-out it owes, the
// relay door a refusal closes, and the question that finds a suspension lifted. It answers when to look again.
func (d *Daemon) settleSignIn() time.Duration {
	wait := removalRefusedAfter
	at := accountsrv.GrantStanding(d.cfg.Home)
	switch {
	case at.State == accountsrv.StateWaiting && !waitsForPerson(at):
		if _, err := accountsrv.Abandon(d.cfg.Home, at.Attempt.DeviceCode); err != nil {
			d.cfg.Log("sign-in: the expired code was not dropped: %v", err)
		}
	case at.State == accountsrv.StateSigningOut:
		wait = d.settleSignOut()
	case at.Reason == accountsrv.Suspended:
		if k, ok := accountsrv.Load(d.cfg.Home); ok {
			// An answer it takes moves the sign-in back; any other leaves it.
			_, _, _ = d.account(k.Server).RelayToken(k.Key)
		}
	}
	d.signin.mu.Lock() // a new sign-in opens its door under it, so the door closed here is the ended one's
	if accountsrv.GrantStanding(d.cfg.Home).Reason == accountsrv.Ended && d.net != nil {
		d.net.stopRelay()
	}
	d.followDeviceCode()
	d.signin.mu.Unlock()
	d.tellSignIn()
	return wait
}

// settleSignOut asks the server to remove this machine when a sign-out owes it, and answers when to look again.
func (d *Daemon) settleSignOut() time.Duration {
	again, err := accountsrv.SettleSignOut(d.cfg.Home)
	if err != nil {
		d.cfg.Log("sign-in: this machine was not removed at the account server, which is asked again: %v", err)
	}
	if again <= 0 {
		return removalRefusedAfter
	}
	return again
}

// signInSignature changes when the sign-in's warning does: its record is outside the database the watcher looks at.
func (d *Daemon) signInSignature() string {
	at := accountsrv.GrantStanding(d.cfg.Home)
	return fmt.Sprint(at.Reason, at.Since)
}

// tellSignIn wakes signin.status waiters and People when the sign-in moved since they were last told. The caller does not hold
// signin.mu.
func (d *Daemon) tellSignIn() {
	at := accountsrv.GrantStanding(d.cfg.Home)
	at.RetryAt = 0 // a sign-out asked again is no move
	d.signin.mu.Lock()
	moved := at != d.signin.seen
	if moved {
		d.signin.seen = at
		d.signin.moved()
	}
	d.signin.mu.Unlock()
	if moved {
		d.peopleAccountChanged()
	}
}
