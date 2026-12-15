package lifecycle

import (
	"github.com/handline/handline/go/data/db"
)

// wake is one wake with a failed statement returned as the error, as Manager's own callers see it.
func (m *Manager) wake(agent string, o WakeOpts) (ok bool, said string, err error) {
	defer catch(&err)
	ok, said = m.wakeAgent(agent, o)
	return ok, said, nil
}

func (m *Manager) cacheExpired(agent, session string, now int64) (yes bool, err error) {
	defer catch(&err)
	return m.cacheExpiredAt(agent, session, now), nil
}

func (m *Manager) owed(agent string, row *db.AgentState) (owed map[string]any, err error) {
	defer catch(&err)
	return m.restartOwed(agent, row), nil
}

func (m *Manager) end(agent, resume string, st SessionStatus, keepPane, paneMayClose bool) (ok bool, why string, err error) {
	defer catch(&err)
	ok, why = m.endSession(agent, resume, st, CloseOpts{KeepPane: keepPane, PaneMayClose: paneMayClose})
	return ok, why, nil
}

// mayTake is what a pick asks of one account.
func (l *Launcher) mayTake(agent, acct string, by Asker) Verdict {
	return l.canTake(l.machineOf(agent), agent, acct, pickAdmits, by)
}
