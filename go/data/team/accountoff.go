package team

// AccountOff is what keeps an agent off Account, the nearest it has to one it may start on: Cause what the app picks its link by, and Why
// in words. Cause is "" when it is none of those below, and all are "" when no account is known. Model is the model id the account lacks, on
// OffNoModel only.
type AccountOff struct{ Cause, Why, Account, Model string }

// The causes of an AccountOff.
const (
	OffPaused       = "paused"
	OffPinnedPaused = "pinned_paused" // the agent is pinned to it
	OffOtherPerson  = "other_person"
	OffRule         = "rule" // its workspace's accounts rule
	OffNoCredits    = "no_credits"
	OffNoModel      = "no_model" // the machine's model list of the account lacks the agent's model
)
