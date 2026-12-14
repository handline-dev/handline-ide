package hooks

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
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

// hosted is, on a runner, what the hooks it forwarded said of each agent's session: the transcript its newest event named, the
// newest time it started, was prompted or ended a turn, and the newest turn it ended at a limit.
type hosted struct {
	mu     sync.Mutex
	agents map[string]hostedSession
}

type hostedSession struct {
	session, transcript string
	turnAt, failedAt    int64
}

// note keeps what a forwarded event says of agent's session.
func (s *hosted) note(agent, kind string, data map[string]any, at int64) {
	switch kind {
	case "SessionStart", "UserPromptSubmit", "Stop", "StopFailure":
	default:
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.agents == nil {
		s.agents = map[string]hostedSession{}
	}
	a := s.agents[agent]
	if t, _ := data["transcript_path"].(string); t != "" { // any event names it: a session that outlived the runner's restart too
		a.session, _ = data["session_id"].(string)
		a.transcript = t
	}
	a.turnAt = max(a.turnAt, at)
	if kind == "StopFailure" {
		a.failedAt = max(a.failedAt, at)
	}
	s.agents[agent] = a
}

// ended is db.TurnEndedSince over the forwarded events: agent's session did something newer than a turn that ended at at, or that
// turn's StopFailure is already sent.
func (s *hosted) ended(agent string, at int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.agents[agent]
	return a.turnAt > at || a.failedAt == at
}

// starts is each agent's newest transcript.
func (s *hosted) starts() []db.NewestStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []db.NewestStart
	for agent, a := range s.agents {
		if a.transcript != "" {
			out = append(out, db.NewestStart{Agent: agent, SessionID: a.session, Transcript: a.transcript})
		}
	}
	return out
}

// NoteLimitStops records, for each agent whose CLI ends a turn on a usage limit without a hook (codex), that turn as the StopFailure a
// hook would have sent: read by LimitStop from the transcript its newest session start named, with the CLI's words as the limit. The
// board finds its sessions in its events; a runner, which has none, in the hooks it forwarded since it started, and sends the
// StopFailure as it sends a hook.
func (h *Recorder) NoteLimitStops() error {
	if h.LimitStop == nil {
		return nil
	}
	if h.Forward != nil {
		return h.forwardLimitStops()
	}
	if h.DB == nil {
		return nil
	}
	starts, err := db.NewestStarts(h.DB)
	if err != nil {
		return err
	}
	for _, s := range starts {
		stop, ok := h.limitStop(s)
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
		if err := h.apply(s.Agent, "StopFailure", limitStopEvent(s, stop), limitStopPrefix+stop.TurnID, stop.At); err != nil {
			return err
		}
	}
	return nil
}

// forwardLimitStops is NoteLimitStops on a runner: a StopFailure the master cannot take now waits in the spool.
func (h *Recorder) forwardLimitStops() error {
	for _, s := range h.hosted.starts() {
		stop, ok := h.limitStop(s)
		if !ok || h.hosted.ended(s.Agent, stop.At) {
			continue
		}
		raw, rid := limitStopEvent(s, stop), limitStopPrefix+stop.TurnID
		var err error
		if spoolWaiting(h.Home) { // after what waits there, in order
			h.hosted.note(s.Agent, "StopFailure", raw, stop.At)
			err = AppendSpool(h.Home, s.Agent, "StopFailure", raw, rid, stop.At)
		} else if err = h.apply(s.Agent, "StopFailure", raw, rid, stop.At); errors.Is(err, ErrUnreached) {
			err = AppendSpool(h.Home, s.Agent, "StopFailure", raw, rid, stop.At)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// limitStop is the turn s's transcript ended on a usage limit, read only when the transcript changed since it was last read.
func (h *Recorder) limitStop(s db.NewestStart) (agent.LimitStop, bool) {
	if !h.limitRead.changed(s.Transcript) {
		return agent.LimitStop{}, false
	}
	return h.LimitStop(s.Account, s.Transcript)
}

func limitStopEvent(s db.NewestStart, stop agent.LimitStop) map[string]any {
	return map[string]any{"hook_event_name": "StopFailure", "session_id": s.SessionID, "transcript_path": s.Transcript,
		"error": "rate_limit", "error_details": stop.Why}
}
