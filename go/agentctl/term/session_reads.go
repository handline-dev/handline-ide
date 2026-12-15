package term

import "time"

type cachedBlocker struct {
	at time.Time
	b  *Blocker
}

// StopWorkAndExit presses Enter on the exit dialog over background work, when StoppingKey allows; never on a truncated read.
func (t *Term) StopWorkAndExit(handle string) (outcome, title, why string) {
	return t.pressDialog(handle, StoppingKey, "Enter", false)
}

// Available is whether the host's own tool can be run.
func (t *Term) Available() bool { return t.Backend.Available() }
