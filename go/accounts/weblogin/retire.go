package weblogin

import (
	"time"

	"github.com/handline/handline/go/data/team"
)

// RetireLoop retries retirement while an earlier config is still in use. Only
// an account with a pending retirement needs a process-table check.
func (m *Manager) RetireLoop(stop <-chan struct{}, accounts func() []string, inUse func(string, string) bool) {
	tick := time.NewTicker(team.RetiredLoginSettle)
	defer tick.Stop()
	run := m.Logout
	if run == nil {
		run = team.RunLogout
	}
	for {
		select {
		case <-stop:
			return
		case now := <-tick.C:
			for _, account := range accounts() {
				if err := team.RetireAccountLogins(m.Home, account, now, inUse, run); err != nil && m.Log != nil {
					m.Log("  login: %s retirement: %v", account, err)
				}
			}
		}
	}
}
