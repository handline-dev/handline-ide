package agent

// Limits is what an account's limits are as its CLI's own files last recorded them: each window, and the limit the vendor said is
// reached ("" none).
type Limits struct {
	// At is the unix second the vendor gave these figures.
	At      int64
	Windows []LimitWindow
	Reached string
	// Plan is the plan the vendor named with them ("" none): codex's plan_type, such as plus or prolite.
	Plan string
}

// LimitWindow is one window of Limits: its length, how much of it is used, and its reset (0 unknown).
type LimitWindow struct {
	Minutes int
	Pct     float64
	Reset   int64
}

// FailedTurn is a turn that ended on an error: its id, when it ended (unix seconds) and the CLI's own words.
type FailedTurn struct {
	TurnID string
	At     int64
	Why    string
	// Error names it as a StopFailure hook would (rate_limit, model_not_found, authentication_failed, overloaded, server_error).
	Error string
	// MayPass is that another try may not hit it again, as the network's or the vendor's own trouble.
	MayPass bool
}

// LocalMeter is an Account whose CLI writes its account's limits into its own files, so they are read there and no process is asked.
// ok is false when nothing there names them yet: unknown, never empty.
type LocalMeter interface {
	Limits(configDir string) (l Limits, ok bool)
}

// HooklessTurns is an Account whose CLI fires no hook for a turn that ends on an error: the turn's end is read from the session's
// transcript, which Transcript finds under the account's config dir ("" when there is none). ok is false when its last turn did not end
// on one.
type HooklessTurns interface {
	Transcript(configDir, sessionID string) string
	FailedTurn(transcript string) (s FailedTurn, ok bool)
}

// OneAccountPerSeat is an Account whose vendor's terms forbid moving a session to another account of its own to get past a limit.
type OneAccountPerSeat interface {
	OneAccountPerSeat() bool
}
