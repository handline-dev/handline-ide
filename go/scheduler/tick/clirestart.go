package tick

import (
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// CauseCLIUpdated is the cause of the restart that gives a session the CLI an update put in place of the one it runs.
const CauseCLIUpdated = "cli_updated"

// CauseSettings is the cause of a restart that applies changed settings.
const CauseSettings = "settings_applied"

// CLIRestartPorts are what restarting a session after an update asks.
type CLIRestartPorts interface {
	CurrentAccount(q db.Q, agent string) string
}

// CLIRestarts starts again, in the same conversation, each session that was open when its device's CLI was updated: the old binary keeps
// running until then, and keeps writing the account's shared files. A session in a turn goes after it.
type CLIRestarts struct{ Ports CLIRestartPorts }

// Sweep restarts one agent that owes it and is at rest: a restart waits for its session to come up, and an update marks many at once,
// so the rest go at the next ticks. One agent's failure is not the tick's.
func (c *CLIRestarts) Sweep(t *Tick, now int64) error {
	owed, err := db.CLIRestartsOwed(t.Q)
	if err != nil {
		return err
	}
	for agent, terminal := range owed {
		restarted := false
		if err := guard(func() { restarted = c.restart(t, agent, terminal) }); err != nil {
			t.logf("  %s: restarting it after a CLI update failed: %v", agent, err)
		}
		if restarted {
			break
		}
	}
	return nil
}

func (c *CLIRestarts) restart(t *Tick, agent, terminal string) bool {
	row := must(db.GetAgentState(t.Q, agent))
	if row == nil || row.Closed() || row.Terminal.String != terminal {
		check(db.ClearCLIRestart(t.Q, agent)) // that session is over: the next one starts the new CLI
		return false
	}
	// A session that cannot be seen now (its machine is not linked) is waited for, not forgotten.
	if row.State != states.Idle || !t.Host.SessionAlive(agent) || !t.Delivery.SessionPresent(agent) || !t.Host.SessionIdle(agent) ||
		t.Delivery.HasBackgroundWork(t.Q, agent) {
		return false
	}
	st := t.Usage.ReadForAgent(agent, c.Ports.CurrentAccount(t.Q, agent))
	// A session never prompted has no conversation to resume: the fresh start in its place would begin with a turn.
	if st.SessionID == "" || must(db.NeverPrompted(t.Q, agent, st.SessionID)) {
		return false
	}
	const fresh = false
	ok, said := t.Lifecycle.RestartAgent(t.Q, agent, st, "daemon", nil, CauseCLIUpdated, fresh)
	if !ok {
		t.sayOnce("cli:"+agent, fmt.Sprintf("  %s: not restarted on the updated CLI yet - %s", agent, said))
		return false
	}
	check(db.ClearCLIRestart(t.Q, agent))
	t.logf("  %s: restarted on the updated CLI, resuming its conversation", agent)
	return true
}
