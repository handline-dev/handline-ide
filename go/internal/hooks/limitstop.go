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

// hostedStart is an agent's newest session as the hooks a runner forwarded named it.
type hostedStart struct {
	agent, session, transcript string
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

// ended is turnEndedSince over the forwarded events: agent's session did something newer than a turn that ended at at, or that
// turn's StopFailure is already sent.
func (s *hosted) ended(agent string, at int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.agents[agent]
	return a.turnAt > at || a.failedAt == at
}

// starts is each agent's newest transcript.
func (s *hosted) starts() []hostedStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []hostedStart
	for agent, a := range s.agents {
		if a.transcript != "" {
			out = append(out, hostedStart{agent, a.session, a.transcript})
		}
	}
	return out
}

// NoteLimitStops records, for each agent whose CLI ends a turn on a usage limit without a hook (codex), that turn as the StopFailure a
// hook would have sent, with the CLI's words as the limit. The board reads the transcript of the session each agent's latest launch
// reported; a runner, which has no board, the transcript the hooks it forwarded since it started named, and sends the StopFailure as
// it sends a hook.
func (h *Recorder) NoteLimitStops() error {
	if h.Limits == nil {
		return nil
	}
	if h.Forward != nil {
		return h.forwardLimitStops()
	}
	if h.DB == nil {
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
		if session == "" || transcript == "" {
			continue
		}
		stop, ok := h.limitStop(acct, transcript)
		if !ok {
			continue
		}
		if done, err := turnEndedSince(h.DB, row.Agent, stop.At); err != nil || done {
			if err != nil {
				return err
			}
			continue
		}
		if err := h.apply(row.Agent, "StopFailure", limitStopEvent(session, transcript, stop), limitStopPrefix+stop.TurnID, stop.At); err != nil {
			return err
		}
	}
	return nil
}

// forwardLimitStops is NoteLimitStops on a runner: the account is "", as the transcript's path names it, and a StopFailure the master
// cannot take now waits in the spool.
func (h *Recorder) forwardLimitStops() error {
	for _, s := range h.hosted.starts() {
		stop, ok := h.limitStop("", s.transcript)
		if !ok || h.hosted.ended(s.agent, stop.At) {
			continue
		}
		raw, rid := limitStopEvent(s.session, s.transcript, stop), limitStopPrefix+stop.TurnID
		var err error
		if spoolWaiting(h.Home) { // after what waits there, in order
			h.hosted.note(s.agent, "StopFailure", raw, stop.At)
			err = AppendSpool(h.Home, s.agent, "StopFailure", raw, rid, stop.At)
		} else if err = h.apply(s.agent, "StopFailure", raw, rid, stop.At); errors.Is(err, ErrUnreached) {
			err = AppendSpool(h.Home, s.agent, "StopFailure", raw, rid, stop.At)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// limitStop is the turn transcript ended on a usage limit, read only when the transcript changed since it was last read.
func (h *Recorder) limitStop(acct, transcript string) (agent.LimitStop, bool) {
	if !h.limitRead.changed(transcript) {
		return agent.LimitStop{}, false
	}
	return h.Limits.LimitStop(acct, transcript)
}

func limitStopEvent(session, transcript string, stop agent.LimitStop) map[string]any {
	return map[string]any{"hook_event_name": "StopFailure", "session_id": session, "transcript_path": transcript,
		"error": "rate_limit", "error_details": stop.Why}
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
