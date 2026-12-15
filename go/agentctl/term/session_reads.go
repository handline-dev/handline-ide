package term

import "time"

type cachedBlocker struct {
	at time.Time
	b  *Blocker
}

// Available is whether the host's own tool can be run.
func (t *Term) Available() bool { return t.Backend.Available() }
