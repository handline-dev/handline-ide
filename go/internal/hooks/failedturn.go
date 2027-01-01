package hooks

import (
	"errors"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
)

// failedTurnPrefix makes a hookless failed turn's request id: one per turn, so each is recorded once.
const failedTurnPrefix = "failed-turn:"

// mayPass marks the StopFailure of a turn another try may get through: its agent stays RUNNING, so the healer takes it up at once.
const mayPass = "may_pass"

// TurnReader reads a turn a CLI ended on an error without a hook (agent.HooklessTurns), by the account a session runs on.
type TurnReader interface {
	// Hookless is whether sessions on account end such a turn without a hook.
	Hookless(account string) bool
	// Transcript is session's transcript on account, "" when it cannot be found.
	Transcript(account, session string) string
	FailedTurn(account, transcript string) (agent.FailedTurn, bool)
}

// stamp is a transcript as it was last read for a failed turn: a file that has not changed since says nothing new.
type stamp struct {
	size int64
	mod  time.Time
}

// read is the transcripts NoteFailedTurns has read, by path.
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
	session, transcript, launch string
	failedAt                    int64
	failedID                    string
}

// hostedStart is an agent's newest session as the hooks a runner forwarded named it.
type hostedStart struct {
	agent, session, transcript, launch string
}

// note keeps what a forwarded event says of agent's session.
func (s *hosted) note(agent, kind string, data map[string]any, at int64, current bool) {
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
	if t, _ := data["transcript_path"].(string); current && t != "" { // any event names it: a session that outlived the runner's restart too
		a.session, _ = data["session_id"].(string)
		a.transcript = t
		a.launch, _ = data["handline_launch"].(string)
	}
	if kind == "StopFailure" && at >= a.failedAt {
		a.failedAt = at
		a.failedID, _ = data["turn_id"].(string)
	}
	s.agents[agent] = a
}

// ended is whether this failure, or a newer one, was already forwarded.
func (s *hosted) ended(agent string, at int64, turnID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.agents[agent]
	return a.failedAt > at || a.failedAt == at && (a.failedID == "" || a.failedID == turnID)
}

// starts is each agent's newest transcript.
func (s *hosted) starts() []hostedStart {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []hostedStart
	for agent, a := range s.agents {
		if a.transcript != "" {
			out = append(out, hostedStart{agent, a.session, a.transcript, a.launch})
		}
	}
	return out
}

// NoteFailedTurns records, for each agent whose CLI ends a turn on an error without a hook (codex), that turn as the StopFailure a
// hook would have sent, with the CLI's words as its details. The board reads the transcript of the session each agent's latest launch
// reported; a runner, which has no board, the transcript the hooks it forwarded since it started named, and sends the StopFailure as
// it sends a hook.
func (h *Recorder) NoteFailedTurns() error {
	if h.FailedTurns == nil {
		return nil
	}
	if h.Forward != nil {
		return h.forwardFailedTurns()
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
		if acct == "" || !h.FailedTurns.Hookless(acct) {
			continue
		}
		session, launch, err := db.LaunchSessionIdentity(h.DB, row.Agent)
		if err != nil {
			return err
		}
		transcript := h.FailedTurns.Transcript(acct, session)
		if session == "" || transcript == "" {
			continue
		}
		turn, ok := h.failedTurn(acct, transcript)
		if !ok {
			continue
		}
		if done, err := db.FailureRecorded(h.DB, row.Agent, turn.At, turn.TurnID); err != nil || done {
			if err != nil {
				return err
			}
			continue
		}
		raw := failedTurnEvent(session, transcript, launch, turn)
		if err := h.apply(row.Agent, "StopFailure", raw, failedTurnPrefix+turn.TurnID, turn.At); err != nil {
			return err
		}
	}
	return nil
}

// forwardFailedTurns is NoteFailedTurns on a runner: the account is "", as the transcript's path names it, and a StopFailure the master
// cannot take now waits in the spool.
func (h *Recorder) forwardFailedTurns() error {
	for _, s := range h.hosted.starts() {
		turn, ok := h.failedTurn("", s.transcript)
		if !ok || h.hosted.ended(s.agent, turn.At, turn.TurnID) {
			continue
		}
		raw, rid := failedTurnEvent(s.session, s.transcript, s.launch, turn), failedTurnPrefix+turn.TurnID
		var err error
		h.heardMu.Lock()
		if spoolWaiting(h.Home) { // after what waits there, in order
			err = AppendSpool(h.Home, s.agent, "StopFailure", raw, rid, turn.At)
			if err == nil {
				err = h.hearWaitingLocked()
			}
			h.heardMu.Unlock()
		} else {
			h.hearLocked(s.agent, "StopFailure", raw, rid, turn.At)
			h.heardMu.Unlock()
			if err = h.apply(s.agent, "StopFailure", raw, rid, turn.At); errors.Is(err, ErrUnreached) {
				h.heardMu.Lock()
				err = AppendSpool(h.Home, s.agent, "StopFailure", raw, rid, turn.At)
				h.heardMu.Unlock()
			}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// failedTurn is the turn transcript ended on an error, read only when the transcript changed since it was last read.
func (h *Recorder) failedTurn(acct, transcript string) (agent.FailedTurn, bool) {
	if !h.turnRead.changed(transcript) {
		return agent.FailedTurn{}, false
	}
	return h.FailedTurns.FailedTurn(acct, transcript)
}

func failedTurnEvent(session, transcript, launch string, turn agent.FailedTurn) map[string]any {
	event := map[string]any{"hook_event_name": "StopFailure", "session_id": session, "transcript_path": transcript,
		"error": turn.Error, "error_details": turn.Why, "turn_id": turn.TurnID, "inferred_turn": true}
	if launch != "" {
		event["handline_launch"] = launch
	}
	if turn.MayPass {
		event[mayPass] = true
	}
	return event
}
