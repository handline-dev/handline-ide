package verdict

import "time"

// StuckKind is which stall the daemon raised on an agent. It is stored beside the stalled row, so nothing reads it out of the row's words.
type StuckKind string

const (
	StuckNone   StuckKind = ""
	StuckTrust  StuckKind = "trust"  // the vendor sits at its folder-trust screen
	StuckDialog StuckKind = "dialog" // a start-up dialog only a person answers
	StuckStart  StuckKind = "start"  // starts for waiting work failed
	StuckWake   StuckKind = "wake"   // wakes started no session
	StuckLogin  StuckKind = "login"  // its account cannot be used and no other can take it; the lift ends it when the account does
	// StuckHandoff is a turn or a handoff that failed: it is retried like a start, and ends with the next start that takes.
	StuckHandoff StuckKind = "handoff"
)

var stuckKinds = map[StuckKind]bool{StuckTrust: true, StuckDialog: true, StuckStart: true, StuckWake: true, StuckLogin: true, StuckHandoff: true}

// ParseStuckKind is the kind a stored word names, StuckNone for none or a word it does not know.
func ParseStuckKind(s string) StuckKind {
	if k := StuckKind(s); stuckKinds[k] {
		return k
	}
	return StuckNone
}

// NeedsPerson is whether the stall waits on a person's answer in the terminal, as against one the daemon retries or gives up on.
func (k StuckKind) NeedsPerson() bool {
	return k == StuckTrust || k == StuckDialog
}

// Immediate is whether the stop needs a person at once, with no tries first: a dialog or trust prompt only a person answers, and a login
// or credits stop that only the account's own return ends.
func (k StuckKind) Immediate() bool {
	return k == StuckTrust || k == StuckDialog || k == StuckLogin
}

// MaxTries is how many tries of one stop fail before a person is needed: below it the stop reads "Retrying (n/3)".
const MaxTries = 3

// Needed is whether a stop of this kind that has had tries failed tries asks for a person: at MaxTries, or at once for a kind only a person
// or an account ends.
func (k StuckKind) Needed(tries int64) bool { return k.Immediate() || tries >= MaxTries }

// RetryAfter is how long to wait before the next try of a stop of this kind after tries failed ones: a minute, doubling, to an hour. A kind
// that waits on a person or an account has no retry on a clock.
func (k StuckKind) RetryAfter(tries int) time.Duration {
	if tries <= 0 || k.Immediate() {
		return 0
	}
	s := backoffBaseS << (tries - 1)
	if tries > 20 || s > backoffMaxS {
		s = backoffMaxS
	}
	return time.Duration(s) * time.Second
}

const (
	backoffBaseS = 60
	backoffMaxS  = 3600
)
