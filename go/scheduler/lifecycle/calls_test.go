package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

// wake is one wake with a failed statement returned as the error, as Manager's own callers see it.
func (m *Manager) wake(agent string, o WakeOpts) (ok bool, said string, err error) {
	defer catch(&err)
	ok, said = m.wakeAgent(agent, o)
	return ok, said, nil
}

func (m *Manager) cacheExpired(session string, now int64) (yes bool, err error) {
	defer catch(&err)
	return m.cacheExpiredAt("a", session, now), nil
}

func (m *Manager) owed(agent string, row *db.AgentState) (owed map[string]any, err error) {
	defer catch(&err)
	return m.restartOwed(agent, row), nil
}

func (m *Manager) end(agent, resume string, st SessionStatus, o CloseOpts) (ok bool, why string, err error) {
	defer catch(&err)
	ok, why = m.endSession(agent, resume, st, o)
	return ok, why, nil
}

// mayTake is what a pick asks of one account.
func (l *Launcher) mayTake(agent, acct string, by Asker) Verdict {
	return l.canTake(l.machineOf(agent), agent, acct, pickAdmits, by)
}

// sayTo queues a say for agent: something waits to be told to it.
func sayTo(t *testing.T, q db.Q, agent, body string) int64 {
	t.Helper()
	rid, err := db.AddRequest(q, db.NewRequest{Requester: "x", Target: agent, Body: body, Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	return rid
}
