package lifecycle

import (
	"fmt"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// logoutHolds is the accounts being logged out, by machine: no session starts on one there while it is held.
type logoutHolds struct {
	starting sync.RWMutex // read-held while a launch is prepared
	mu       sync.Mutex
	held     map[[2]string]int
}

// HoldLogout keeps new sessions off acct on node, "" for this one, until release. It returns once every launch that could have passed
// the hold has been kept, so the account's users read after it are all of them.
func (l *Launcher) HoldLogout(node, acct string) (release func()) {
	h, key := &l.logouts, [2]string{node, acct}
	h.mu.Lock()
	if h.held == nil {
		h.held = map[[2]string]int{}
	}
	h.held[key]++
	h.mu.Unlock()
	h.starting.Lock() // the barrier: a launch under way ends first, and a later one sees the hold
	//nolint:staticcheck // SA2001: taking the lock is the whole wait
	h.starting.Unlock()
	return sync.OnceFunc(func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.held[key]--; h.held[key] == 0 {
			delete(h.held, key)
		}
	})
}

func (l *Launcher) loggingOut(node, acct string) bool {
	l.logouts.mu.Lock()
	defer l.logouts.mu.Unlock()
	return l.logouts.held[[2]string{node, acct}] > 0
}

// EndForLogout ends agent's session because its account is being logged out, whatever the session is doing: a turn under way, a dialog
// and background work hold no logout a person confirmed. Its conversation is kept, and nothing starts it again from here. ok is true
// with no session to end. The caller holds the terminal (TakeForLogout).
func (m *Manager) EndForLogout(agent string) (ok bool, said string, err error) {
	defer catch(&err)
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return true, "", nil
	}
	if m.stillEnding(agent) {
		return false, StillEndingWhy, nil
	}
	end, why := m.prepareLogoutEnd(agent)
	if why != "" {
		return false, why, nil
	}
	handle := must(db.Terminal(m.Q, agent))
	_, status := m.termSession(agent)
	if row.Closed() && handle == "" && status == "" && end == nil { // closed, with no start under way
		return true, "", nil
	}
	st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	if end == nil {
		m.recordUnlessKept(agent, st.SessionID, "ended for a logout with no handoff")
	} else if !(&Mover{M: m}).endStillCurrent(*end) {
		return false, "the session end changed: try again", nil
	}
	switch {
	case handle == "":
		m.recordClosed(agent, st.SessionID, st)
	case status == "": // no session process seen, though one may be coming up in the terminal
		if closed, why := m.Term.CloseTerminal(handle); !closed {
			return false, "its terminal would not close: " + why, nil
		}
		check(sessionstate.Terminal(m.Q, agent, "", row.Worktree.String))
		m.recordClosed(agent, st.SessionID, st)
	default:
		if ended, why := m.endSession(agent, st.SessionID, st, nil); !ended {
			return false, why, nil
		}
		if pid, left := m.termSession(agent); left != "" && pid != 0 && !m.TermRun.PidGone(pid) {
			return false, fmt.Sprintf("a second session of it (pid %d) runs outside its terminal; end it by hand", pid), nil
		}
	}
	if end != nil {
		finished, err := sessionstate.FinishHandoffEnd(m.Q, *end, sessionstate.HandoffFinish{ForceDegraded: true, History: "its account was logged out", Work: func(q db.Q) error {
			return sessionstate.HandoffEnded(q, agent, "its account was logged out")
		}})
		check(err)
		if !finished {
			return false, "the session end changed: try again", nil
		}
	} else if row.State == states.Handoff {
		check(sessionstate.HandoffEnded(m.Q, agent, "its account was logged out"))
	}
	return true, "", nil
}

func (m *Manager) prepareLogoutEnd(agent string) (*sessionstate.End, string) {
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	if end == nil {
		return nil, ""
	}
	end = must(sessionstate.ClaimEnd(m.Q, *end))
	if end == nil {
		return nil, "the session end changed: try again"
	}
	if end.Step == "saving_note" {
		end, _ = m.captureHandoffEnd(*end)
		if end == nil {
			return nil, "the session end changed: try again"
		}
	}
	if end.Step == "ending" {
		if !(&Mover{M: m}).endStillCurrent(*end) {
			return nil, "the session end changed: try again"
		}
		(&Mover{M: m}).archiveEnd(agent)
	}
	return end, ""
}

// TakeForLogout takes agent's terminal for a logout to end its session under, waiting out a start or a close under way for as long as
// a session is given to end.
func (m *Manager) TakeForLogout(agent string) (release func(), ok bool) {
	release, ok = m.Typing.TakeTerminal(agent)
	for waited := 0; !ok && waited < supervisor.EndWaitS; waited += supervisor.EndPollS {
		m.sleep(supervisor.EndPollS * time.Second)
		release, ok = m.Typing.TakeTerminal(agent)
	}
	return release, ok
}
