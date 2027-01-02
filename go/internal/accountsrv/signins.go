package accountsrv

import (
	"errors"
	"time"

	"github.com/handline/handline/go/kit/protected"
)

// A sign-out the server did not take is asked again: soon after no answer, later after its refusal.
const (
	unansweredRetry = time.Minute
	refusedRetry    = 10 * time.Minute
)

// Standing is where a sign-in stands, without its keys; Attempt still holds its device code, which is a secret.
type Standing struct {
	State    State
	Reason   Reason // why it is refused; also Ended while waiting to sign in again after that
	Email    string
	Provider string
	Owner    bool // of the grant: an owner machine whose key is in use
	Since    int64
	RetryAt  int64
	Attempt  Attempt // Waiting only
}

var states = map[phase]State{signedOut: StateSignedOut, waiting: StateWaiting, waitingEnded: StateWaiting, signedIn: StateSignedIn,
	ended: StateRefused, suspended: StateRefused, signingOut: StateSigningOut}

func (r record) view() Standing {
	s := Standing{State: states[r.phase()], Reason: r.Reason, Email: r.Email, Provider: r.Provider,
		Owner: r.usable() && r.Owner, Since: r.Since, RetryAt: r.RetryAt}
	if r.Attempt != nil {
		s.Attempt = *r.Attempt
	}
	return s
}

// GrantStanding is where home's own sign-in stands.
func GrantStanding(home string) Standing { return read(home, grantName).view() }

// AppStanding is where home's Mac app sign-in stands.
func AppStanding(home string) Standing { return read(home, appKeyName).view() }

// Wait keeps the device code a, unless one still good is kept already, and answers the one kept; a zero Attempt when the sign-in
// is not one a device code can start.
func Wait(home string, a Attempt) (kept Attempt, err error) {
	_, err = step(home, grantName, deviceStarted, nil, func(r *record) {
		if r.Attempt == nil || r.Attempt.ExpiresAt <= time.Now().Unix() {
			r.Attempt = &a
		}
		kept = *r.Attempt
	})
	return kept, err
}

func waitsFor(deviceCode string) func(record) bool {
	return func(r record) bool { return r.Attempt != nil && r.Attempt.DeviceCode == deviceCode }
}

// Approve keeps k, the grant the approval of deviceCode made; not when that attempt is over.
func Approve(home, deviceCode string, k Kept) (bool, error) {
	return step(home, grantName, approved, waitsFor(deviceCode), func(r *record) { r.Kept = k })
}

// Abandon ends the attempt of deviceCode, back to where it came from; false when it is over.
func Abandon(home, deviceCode string) (bool, error) {
	return step(home, grantName, abandoned, waitsFor(deviceCode), nil)
}

// SignOut starts home's sign-out: its key is used no more from now, and SettleSignOut removes this device at the server.
func SignOut(home string) (moved bool, err error) {
	moved, err = step(home, grantName, signOut, nil, nil)
	if err != nil {
		return false, err
	}
	return moved, KeepLoginOwner(home, "")
}

// SignOutApp starts the Mac app's sign-out; SettleAppSignOut revokes its key at the server.
func SignOutApp(home string) error {
	_, err := step(home, appKeyName, signOut, nil, nil)
	return err
}

// Leave drops the place a cluster gave this home, as it leaves that cluster: the home's own sign-in stays, and so does a sign-out
// still owed.
func Leave(home string) error {
	dropped := false
	err := protected.New(home).Update(NS, grantName, func(raw string, ok bool) (string, bool, error) {
		r := decode(raw)
		dropped = !r.Own && r.State != StateSigningOut
		return "", dropped && ok, nil
	})
	if err != nil || !dropped {
		return err
	}
	return KeepLoginOwner(home, "")
}

// SettleSignOut asks the server to remove this device when a sign-out owes it and it is due. wait is how long until it is due again,
// 0 when nothing is owed; err is why the server did not take it this time.
func SettleSignOut(home string) (wait time.Duration, err error) {
	return settle(home, grantName, dueOnly)
}

// SettleAppSignOut is SettleSignOut for the Mac app's key.
func SettleAppSignOut(home string) (wait time.Duration, err error) {
	return settle(home, appKeyName, dueOnly)
}

// MaySignIn says, before a sign-in code is spent, whether home could keep what it makes: not while the account is suspended
// (ErrSuspended), nor while a sign-out is owed (ErrSigningOut), which the server is asked once more to finish first.
func MaySignIn(home string) error { return may(home, grantName) }

// MaySignInApp is MaySignIn for the Mac app's key.
func MaySignInApp(home string) error { return may(home, appKeyName) }

func may(home, name string) error {
	// Whether the server took it this time is what the record says next.
	_, _ = settle(home, name, atOnce)
	return refusal(read(home, name).phase(), redeemed)
}

const (
	dueOnly = false
	atOnce  = true
)

// remove asks the server to drop what a sign-out of the record name owes it.
func remove(name string, r record) error {
	if name == appKeyName {
		return New(r.Server).RevokeAppKey(r.Key)
	}
	return New(r.Server).RemoveDevice(r.Key, r.Device)
}

func settle(home, name string, now bool) (time.Duration, error) {
	r := read(home, name)
	if r.State != StateSigningOut {
		return 0, nil
	}
	if wait := time.Until(time.Unix(r.RetryAt, 0)); wait > 0 && !now {
		return wait, nil
	}
	same := func(kept record) bool { return kept.Key == r.Key }
	refused := remove(name, r)
	if refused == nil || Is(refused, "unauthorized") { // a key the server no longer knows has nothing left there
		_, err := step(home, name, removed, same, nil)
		return 0, err
	}
	after := unansweredRetry
	if Refused(refused) {
		after = refusedRetry
	}
	_, err := step(home, name, removalFailed, same, func(kept *record) { kept.RetryAt = time.Now().Add(after).Unix() })
	return after, errors.Join(refused, err)
}
