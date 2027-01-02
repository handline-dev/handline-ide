package supervisor

import (
	"os"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
)

// Seeing and typing at an agent's session.

const (
	// DrawnFreshS is how long one screen read's answer holds.
	DrawnFreshS = 5
	// EndPollS is the pause between two looks at whether a session has ended, within EndWaitS.
	EndPollS = 1
)

// TableListsSession is what the process table says: yes if it lists a session for the agent, no if not; known false when it could not be read.
func (e *Env) TableListsSession(agent string) (yes, known bool) {
	sessions, ok := e.Observer.LiveSessions()
	if !ok {
		return false, false
	}
	return sessions[agent], true
}

// screenDrawsSession is whether the agent's terminal draws a session right now: the screen's word, held DrawnFreshS.
func (e *Env) screenDrawsSession(agent string) bool {
	e.init()
	e.mu.Lock()
	hit, have := e.drawn[agent]
	e.mu.Unlock()
	if have && e.nowT().Sub(hit.at) <= DrawnFreshS*time.Second {
		return hit.yes
	}
	handle := must(db.Terminal(e.DB, agent))
	answer := handle != "" && e.Terminal.Available() && e.SessionStillDrawn(handle)
	e.mu.Lock()
	e.drawn[agent] = drawnAt{e.nowT(), answer}
	e.mu.Unlock()
	return answer
}

// SessionPresent is whether there is a session to type into, or only the shell it left behind. Fail-closed, with two witnesses: a
// process the table lists, or a session drawn on the agent's terminal. An unreadable table with nothing drawn is a no.
func (e *Env) sessionPresent(agent string) bool {
	if yes, _ := e.TableListsSession(agent); yes {
		return true
	}
	return e.screenDrawsSession(agent)
}

// SessionStillDrawn is whether an agent's session is still drawn on this terminal's screen. A screen that cannot be read is not a yes.
func (e *Env) SessionStillDrawn(handle string) bool {
	if handle == "" {
		return false
	}
	session, known := e.Terminal.SessionOnScreen(handle)
	return session && known
}

// SessionOnScreen preserves whether the terminal could be read, for recovery after a wake.
func (e *Env) SessionOnScreen(handle string) (bool, bool) {
	if handle == "" {
		return false, false
	}
	return e.Terminal.SessionOnScreen(handle)
}

// WaitForSession is whether the launch typed started a session, within timeoutS. With a prompt file, the session counts only once that
// file is gone.
func (e *Env) WaitForSession(agent string, timeoutS int, prompt string) bool {
	deadline := e.nowT().Add(time.Duration(timeoutS) * time.Second)
	for {
		sessions, ok := e.Observer.LiveSessions()
		up := ok && sessions[agent]
		if !up {
			// A runner's session is not in this machine's process table: its own screen says whether it is up.
			if h := must(db.Terminal(e.DB, agent)); h != "" {
				if _, _, onRunner := term.OnRunner(h); onRunner {
					up = e.SessionStillDrawn(h)
				}
			}
		}
		if up && (prompt == "" || !fileExists(prompt)) {
			return true
		}
		if !e.nowT().Before(deadline) {
			return false
		}
		e.sleep(time.Second)
	}
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// clearOwed is when the agent was told its clear is coming, 0 when none is owed.
func (e *Env) clearOwed(q db.Q, agent string) int64 { return must(db.Cursor(q, "clear_owed:"+agent)) }

// WallReason is why typing at this agent's open session would only spend quota, "" for none. Checked where the keystrokes are sent.
func (e *Env) wallReason(q db.Q, agent string, row *db.AgentState) string {
	if e.Waits.AtLimit(q, agent) {
		return addr.Ref(agent) + " is at its usage limit"
	}
	if row == nil {
		row = stateOf(q, agent)
	}
	if row != nil && row.State == states.Parked && !row.ClosedAt.Valid {
		if kind := must(db.LastHandoffTrigger(q, agent)); kind != "" && e.Sessions.MovableTrigger(kind) {
			return addr.Ref(agent) + " is parked until its usage window rolls over"
		}
	}
	return ""
}

func (e *Env) liveSession(q db.Q, agent string) string {
	if e.Sessions == nil {
		return ""
	}
	return e.Sessions.LiveSession(q, agent)
}

// SessionChanged is whether the session on screen is a different one from the one the head was typed into. An id that cannot be read
// is not a difference.
func (e *Env) sessionChanged(q db.Q, agent string) bool {
	live := e.liveSession(q, agent)
	return live != "" && live != must(db.NotifiedSession(q, agent))
}

// TypeNotice tells one line to an agent's open session. False when it has none: nothing is typed at a terminal.
func (e *Env) TypeNotice(q db.Q, agent, text string) (sent bool, err error) {
	defer Catch(&err)
	if !e.structuredAgent(agent) {
		return false, nil
	}
	state, _ := e.sendOnce(q, agent, e.nextOp(q, "notice"), text, delivery.Now)
	return state != NotSent, nil
}

// NoteFailure remembers why the agent's wake or start failed this tick; "" forgets it.
func (e *Env) NoteFailure(agent, why string) {
	e.init()
	e.mu.Lock()
	defer e.mu.Unlock()
	if why != "" {
		e.failed[agent] = failure{why, e.now()}
	} else {
		delete(e.failed, agent)
	}
}

// NoteHold remembers why work could not reach the agent this tick; "" forgets it. contestable is for a reason a screen read gives and the
// agent's own state may contradict.
func (e *Env) NoteHold(agent, why string, contestable bool) {
	e.noteHeld(agent, noted{why: why, contestable: contestable})
}

// noteHeld is NoteHold of note, as of now.
func (e *Env) noteHeld(agent string, note noted) {
	e.init()
	e.mu.Lock()
	defer e.mu.Unlock()
	if note.why != "" {
		note.at = e.now()
		e.noted[agent] = note
	} else {
		delete(e.noted, agent)
	}
}

// notContestable is NoteHold's word for a reason the daemon itself holds to, which no state read can contradict.
const notContestable = false

// HeldFreshS is how long a recorded reason stays true without being renewed.
const HeldFreshS = 30

// FailedReason is why the agent's latest wake or start failed, "" when that is not recent.
func (e *Env) FailedReason(agent string, now int64) string {
	e.init()
	e.mu.Lock()
	defer e.mu.Unlock()
	if f, ok := e.failed[agent]; ok && now-f.at <= HeldFreshS {
		return f.why
	}
	return ""
}

// FailedSince is why the agent's latest wake or start failed, when that was noted at since or later; "" otherwise.
func (e *Env) FailedSince(agent string, since int64) string {
	e.init()
	e.mu.Lock()
	defer e.mu.Unlock()
	if f, ok := e.failed[agent]; ok && f.at >= since {
		return f.why
	}
	return ""
}

// HeldReason is (why, contestable) the agent's work was not typed on its latest try; ok false when that is not recent.
func (e *Env) HeldReason(agent string, now int64) (why string, contestable, ok bool) {
	n, ok := e.heldNote(agent, now)
	return n.why, n.contestable, ok
}

// heldNote is HeldReason's record, with where its words come from.
func (e *Env) heldNote(agent string, now int64) (noted, bool) {
	e.init()
	e.mu.Lock()
	defer e.mu.Unlock()
	if n, have := e.noted[agent]; have && now-n.at <= HeldFreshS {
		return n, true
	}
	return noted{}, false
}
