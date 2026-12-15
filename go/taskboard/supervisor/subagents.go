package supervisor

import (
	"fmt"

	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
)

// SubagentsRunning is how many of agent's own subagents its last Stop said still run past its turn: 0 when none do, or once the
// background grace since that Stop is over, for one whose end was never heard.
func (e *Env) SubagentsRunning(agent string, now int64) int {
	if e.Subagents == nil {
		return 0
	}
	n, since := e.Subagents(agent)
	if n == 0 || now-since >= states.BgGraceS {
		return 0
	}
	return n
}

// SubagentWait is why agent takes no new task now ("@amy waits for its 2 subagents"), "" when SubagentsRunning is none. A person's
// message and a send-now task are not held by it.
func (e *Env) SubagentWait(agent string, now int64) string {
	n := e.SubagentsRunning(agent, now)
	if n == 0 {
		return ""
	}
	return addr.Ref(agent) + " waits for " + Subagents(n)
}

// AtWork is whether agent is in a turn, or past one and waiting for its own subagents.
func (e *Env) AtWork(agent string) bool {
	return e.midTurn(agent) || e.SubagentWait(agent, e.now()) != ""
}

// Subagents names n of an agent's subagents as the waits say them: "its subagent", "its 2 subagents".
func Subagents(n int) string {
	if n == 1 {
		return "its subagent"
	}
	return fmt.Sprintf("its %d subagents", n)
}
