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
	// StuckStuck is the healer out of steps: the agent stays hung or unreached after a retry, a restart and a relaunch.
	StuckStuck StuckKind = "stuck"
	// StuckModel is a turn refused because its CLI or its login has no such model: the same start would be refused again.
	StuckModel StuckKind = "model"
)

// ModelNotFound is the StopFailure error of a turn refused for a model the CLI or its login does not have.
const ModelNotFound = "model_not_found"

var stuckKinds = map[StuckKind]bool{StuckTrust: true, StuckDialog: true, StuckStart: true, StuckWake: true, StuckLogin: true, StuckHandoff: true, StuckStuck: true, StuckModel: true}

// ParseStuckKind is the kind a stored word names, StuckNone for none or a word it does not know.
func ParseStuckKind(s string) StuckKind {
	if k := StuckKind(s); stuckKinds[k] {
		return k
	}
	return StuckNone
}

// Title is the words a person reads for a stop of this kind, "" for a kind that has no card of its own.
func (k StuckKind) Title() string {
	switch k {
	case StuckTrust:
		return "Waiting for folder trust"
	case StuckDialog:
		return "Stuck at a start-up dialog"
	case StuckStart, StuckModel:
		return "Won't start"
	case StuckWake:
		return "Woke but didn't start"
	case StuckLogin:
		return "No account can run it"
	case StuckStuck:
		return "Stopped answering"
	}
	return ""
}

// NeedsPerson is whether the stall waits on a person's answer in the terminal, as against one the daemon retries or gives up on.
func (k StuckKind) NeedsPerson() bool {
	return k == StuckTrust || k == StuckDialog
}

// Immediate is whether the stop needs a person at once, with no tries first: a dialog or trust prompt only a person answers, a login
// or credits stop that only the account's own return ends, a model its start cannot have, and the healer's last rung, which is its own tries already.
func (k StuckKind) Immediate() bool {
	return k == StuckTrust || k == StuckDialog || k == StuckLogin || k == StuckStuck || k == StuckModel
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
