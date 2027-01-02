package lifecycle

import (
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// AgentLocks serialises lifecycle acts on one agent: a tick and a person asking for the same move, or a spawn, must not act twice. The zero value is ready; a nil *AgentLocks locks nothing.
type AgentLocks struct {
	mu    sync.Mutex
	locks map[string]*sync.Mutex
}

// Lock takes agent's lock; the returned func releases it.
func (a *AgentLocks) Lock(agent string) func() {
	if a == nil {
		return func() {}
	}
	a.mu.Lock()
	if a.locks == nil {
		a.locks = map[string]*sync.Mutex{}
	}
	l := a.locks[agent]
	if l == nil {
		l = &sync.Mutex{}
		a.locks[agent] = l
	}
	a.mu.Unlock()
	l.Lock()
	return l.Unlock
}

func (m *Manager) lockAgent(agent string) func() {
	m.once.Do(func() {
		if m.Locks == nil {
			m.Locks = &AgentLocks{}
		}
	})
	return m.Locks.Lock(agent)
}

// recordClosed is what a session that has ended leaves: the closed mark and the way back.
func (m *Manager) recordClosed(agent, resume string, st SessionStatus) {
	check(m.recordClosedOn(m.Q, agent, resume, st))
	m.Log("  %s: session closed (resume %s)", agent, orUnknown(st.SessionID))
}

func (m *Manager) recordClosedOn(q db.Q, agent, resume string, st SessionStatus) error {
	if err := sessionstate.Ended(q, agent, resume, "session closed while idle"); err != nil {
		return err
	}
	var sv any
	if st.SessionID != "" {
		sv = st.SessionID
	}
	_, err := db.AddEvent(q, agent, "close", db.KV{K: "session", V: sv}, db.KV{K: "ctx_pct", V: st.CtxPct})
	return err
}

// waitIdle waits for the turn a forced close or restart must not cut off.
func (m *Manager) waitIdle(handle string) bool {
	return handle != "" && m.Term.WaitIdle(handle)
}
