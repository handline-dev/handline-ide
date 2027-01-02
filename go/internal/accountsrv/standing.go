package accountsrv

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/handline/handline/go/kit/protected"
)

// State is where a sign-in stands. Two sign-ins have one each: this home's grant and the Mac app's account key (docs/account-server.md).
type State string

const (
	StateSignedOut  State = "signed_out"
	StateWaiting    State = "waiting" // a device code the person has yet to approve
	StateSignedIn   State = "signed_in"
	StateRefused    State = "refused" // the server no longer takes the key, for Reason
	StateSigningOut State = "signing_out"
)

// Reason is why the server refuses a sign-in.
type Reason string

const (
	Ended     Reason = "ended"     // the key is gone: only a new sign-in helps
	Suspended Reason = "suspended" // the server may take the same key again
)

// Attempt is a device code waiting for the person. DeviceCode is a secret: it reaches no reply, log or error.
type Attempt struct {
	Server     string `json:"server"`
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
	VerifyURL  string `json:"verify_url"`
	Interval   int64  `json:"interval,omitempty"`
	ExpiresAt  int64  `json:"expires_at"`
}

// ErrSuspended and ErrSigningOut refuse a new sign-in by name.
var (
	ErrSuspended  = &Error{Status: http.StatusForbidden, Code: "suspended"}
	ErrSigningOut = &Error{Status: http.StatusConflict, Code: "signing_out"}
)

// standing is what a record keeps beside the sign-in itself. No state is signed in, as a record with a key alone has always been.
type standing struct {
	State   State    `json:"state,omitempty"`
	Reason  Reason   `json:"reason,omitempty"`
	Since   int64    `json:"since,omitempty"`    // when the server refused it
	RetryAt int64    `json:"retry_at,omitempty"` // when a sign-out is next asked of the server
	Attempt *Attempt `json:"attempt,omitempty"`
}

// record is one sign-in as the protected store keeps it. The app key's holds Server, Key, Email and Provider of Kept.
type record struct {
	Kept
	standing
}

// phase is a record's place in the table: its State, split by what Refused and Waiting came from.
type phase int

const (
	signedOut phase = iota
	waiting
	waitingEnded // waiting to sign in again after the key was refused
	signedIn
	ended
	suspended
	signingOut
)

type event int

const (
	deviceStarted event = iota
	redeemed            // a person's sign-in code redeemed
	approved            // the device code approved
	abandoned           // the device code cancelled, denied or expired
	unauthorized        // the server no longer takes the key
	suspension          // the server says the account is suspended
	accepted            // the server took a call made with the key
	signOut
	removed // the server dropped what the sign-out owed it
	removalFailed
	placed // a cluster gave this home a place
)

// table is every step of a sign-in. An event a phase has none for changes nothing.
var table = map[phase]map[event]phase{
	signedOut: {deviceStarted: waiting, redeemed: signedIn, placed: signedIn},
	waiting:   {deviceStarted: waiting, redeemed: signedIn, placed: signedIn, approved: signedIn, abandoned: signedOut, signOut: signedOut},
	waitingEnded: {deviceStarted: waitingEnded, redeemed: signedIn, placed: signedIn, approved: signedIn, abandoned: ended,
		signOut: signingOut},
	signedIn:   {redeemed: signedIn, placed: signedIn, accepted: signedIn, unauthorized: ended, suspension: suspended, signOut: signingOut},
	ended:      {deviceStarted: waitingEnded, redeemed: signedIn, placed: signedIn, signOut: signingOut},
	suspended:  {placed: signedIn, accepted: signedIn, unauthorized: ended, signOut: signingOut},
	signingOut: {signOut: signingOut, unauthorized: signedOut, removed: signedOut, removalFailed: signingOut},
}

func (r record) phase() phase {
	switch r.State {
	case StateWaiting:
		if r.Reason == Ended {
			return waitingEnded
		}
		return waiting
	case StateRefused:
		if r.Reason == Suspended {
			return suspended
		}
		return ended
	case StateSigningOut:
		return signingOut
	}
	if r.Key != "" && r.Server != "" {
		return signedIn
	}
	return signedOut
}

// usable is whether the record's key may be used: a refused one still is, so the server can take it again.
func (r record) usable() bool { return r.Key != "" && r.Server != "" && r.State != StateSigningOut }

// enter moves the record from one phase to another.
func (r *record) enter(from, to phase) {
	if from == to {
		return
	}
	r.RetryAt = 0
	if to != waiting && to != waitingEnded {
		r.Attempt = nil
	}
	switch to {
	case signedOut, signedIn:
		r.State, r.Reason, r.Since = "", "", 0
	case waiting:
		r.State, r.Reason = StateWaiting, ""
	case waitingEnded:
		r.State = StateWaiting
	case ended:
		if from != waitingEnded { // a sign-in given up leaves the refusal as old as it was
			r.Since = time.Now().Unix()
		}
		r.State, r.Reason = StateRefused, Ended
	case suspended:
		r.State, r.Reason, r.Since = StateRefused, Suspended, time.Now().Unix()
	case signingOut:
		r.State, r.Reason, r.Since = StateSigningOut, "", 0
	}
}

func decode(raw string) record {
	var r record
	if json.Unmarshal([]byte(raw), &r) != nil {
		return record{}
	}
	return r
}

func read(home, name string) record {
	raw, ok := protected.New(home).Get(NS, name)
	if !ok {
		return record{}
	}
	return decode(raw)
}

// step runs one event on the record name under its lock, which holds across processes. about, when set, says whether the record is
// still the one the caller acted on: a late answer about an old key or code changes nothing. with changes what the record holds when the
// table takes the event. moved is whether the phase changed and was kept. A new sign-in the table refuses is ErrSuspended or
// ErrSigningOut.
func step(home, name string, ev event, about func(record) bool, with func(*record)) (moved bool, err error) {
	err = protected.New(home).Update(NS, name, func(raw string, ok bool) (string, bool, error) {
		r := decode(raw)
		if about != nil && !about(r) {
			return "", false, nil
		}
		from := r.phase()
		to, known := table[from][ev]
		if !known {
			return "", false, refusal(from, ev)
		}
		if with != nil {
			with(&r)
		}
		r.enter(from, to)
		moved = from != to
		if to == signedOut {
			return "", ok, nil
		}
		b, err := json.Marshal(r)
		return string(b), string(b) != raw, err
	})
	return moved && err == nil, err
}

func refusal(from phase, ev event) error {
	switch {
	case from == suspended && (ev == redeemed || ev == deviceStarted):
		return ErrSuspended
	case from == signingOut && (ev == redeemed || ev == placed || ev == deviceStarted):
		return ErrSigningOut
	}
	return nil
}
