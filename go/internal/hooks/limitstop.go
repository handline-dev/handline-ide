package hooks

import (
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
)

// limitStopPrefix makes a hookless limit's request id: one per turn, so each is recorded once.
const limitStopPrefix = "limit-stop:"

// stamp is a transcript as it was last read for a limit stop: a file that has not changed since says nothing new.
type stamp struct {
	size int64
	mod  time.Time
}

// read is the transcripts NoteLimitStops has read, by path.
type read struct {
	mu   sync.Mutex
	seen map[string]stamp
}

// changed is whether path differs from when it was last asked about, and notes it as it is now.
func (r *read) changed(path string) bool {
	fi, err := os.Stat(path)
	if err != nil {
		return false
	}
	now := stamp{fi.Size(), fi.ModTime()}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen == nil {
		r.seen = map[string]stamp{}
	}
	was, ok := r.seen[path]
	r.seen[path] = now
	return !ok || was != now
}

// NoteLimitStops records, for each agent whose CLI ends a turn on a usage limit without a hook (codex), that turn as the StopFailure a
// hook would have sent: read by LimitStop from the transcript its newest session start named, with the CLI's words as the limit. The
// board's own sessions only: a runner has no board to read them from.
func (h *Recorder) NoteLimitStops() error {
	if h.Forward != nil || h.DB == nil || h.LimitStop == nil {
		return nil
	}
	starts, err := db.NewestStarts(h.DB)
	if err != nil {
		return err
	}
	for _, s := range starts {
		if !h.limitRead.changed(s.Transcript) {
			continue
		}
		stop, ok := h.LimitStop(s.Account, s.Transcript)
		if !ok {
			continue
		}
		done, err := db.TurnEndedSince(h.DB, s.Agent, stop.At)
		if err != nil {
			return err
		}
		if done {
			continue
		}
		raw := map[string]any{"hook_event_name": "StopFailure", "session_id": s.SessionID, "transcript_path": s.Transcript,
			"error": "rate_limit", "error_details": stop.Why}
		if err := h.apply(s.Agent, "StopFailure", raw, limitStopPrefix+stop.TurnID, stop.At); err != nil {
			return err
		}
	}
	return nil
}
