package hooks

import (
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
)

// limitStopPrefix makes a hookless limit's request id: one per turn, so each is recorded once.
const limitStopPrefix = "limit-stop:"

// LimitReader reads a turn a CLI ended on a usage limit without a hook (agent.HooklessLimit), by the account a session runs on.
type LimitReader interface {
	// Hookless is whether sessions on account end such a turn without a hook.
	Hookless(account string) bool
	// Transcript is session's transcript on account, "" when it cannot be found.
	Transcript(account, session string) string
	LimitStop(account, transcript string) (agent.LimitStop, bool)
}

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
// hook would have sent: read from the transcript of the session its latest launch reported, with the CLI's words as the limit. The
// board's own sessions only: a runner has no board to read them from.
func (h *Recorder) NoteLimitStops() error {
	if h.Forward != nil || h.DB == nil || h.Limits == nil {
		return nil
	}
	rows, err := db.AllAgentStates(h.DB)
	if err != nil {
		return err
	}
	for _, row := range rows {
		acct := row.Account.String
		if acct == "" || !h.Limits.Hookless(acct) {
			continue
		}
		session, err := db.LaunchSession(h.DB, row.Agent)
		if err != nil {
			return err
		}
		transcript := h.Limits.Transcript(acct, session)
		if session == "" || transcript == "" || !h.limitRead.changed(transcript) {
			continue
		}
		stop, ok := h.Limits.LimitStop(acct, transcript)
		if !ok {
			continue
		}
		if done, err := turnEndedSince(h.DB, row.Agent, stop.At); err != nil || done {
			if err != nil {
				return err
			}
			continue
		}
		raw := map[string]any{"hook_event_name": "StopFailure", "session_id": session, "transcript_path": transcript,
			"error": "rate_limit", "error_details": stop.Why}
		if err := h.apply(row.Agent, "StopFailure", raw, limitStopPrefix+stop.TurnID, stop.At); err != nil {
			return err
		}
	}
	return nil
}

// turnEndedSince is whether something the agent's session did is newer than a turn that ended at at: a turn or a session start after
// it, or its own StopFailure already recorded.
func turnEndedSince(q db.Q, agent string, at int64) (bool, error) {
	after, ok, err := db.LastEventOfTS(q, agent, []string{"SessionStart", "UserPromptSubmit", "Stop", "StopFailure"})
	if err != nil || ok && after > at {
		return ok && after > at, err
	}
	wall, ok, err := db.LastEventOfTS(q, agent, []string{"StopFailure"})
	return ok && wall >= at, err
}
