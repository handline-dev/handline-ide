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

// LimitStop is a turn that ended on a usage limit: its id, when it ended (unix seconds) and the CLI's own words.
type LimitStop struct {
	TurnID string
	At     int64
	Why    string
}

// LocalMeter is an Account whose CLI writes its account's limits into its own files, so they are read there and no process is asked.
// ok is false when nothing there names them yet: unknown, never empty.
type LocalMeter interface {
	Limits(configDir string) (l Limits, ok bool)
}

// HooklessLimit is an Account whose CLI fires no hook for a turn that ends on a usage limit: the turn's end is read from the session's
// transcript, which Transcript finds under the account's config dir ("" when there is none). ok is false when its last turn did not end
// on one.
type HooklessLimit interface {
	Transcript(configDir, sessionID string) string
	LimitStop(transcript string) (s LimitStop, ok bool)
}

// OneAccountPerSeat is an Account whose vendor's terms forbid moving a session to another account of its own to get past a limit.
type OneAccountPerSeat interface {
	OneAccountPerSeat() bool
}
