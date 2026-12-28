package lifecycle

import (
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/textsafe"
)

// runnerWait is why a wake of a closed agent waits for the runner Mac its terminal is on, which has its conversation: "" when its terminal
// is not on a runner or that runner can start it now. A wait counts toward no stall, and the next tick asks again.
func (m *Manager) runnerWait(agent string) string {
	said := m.runnerSaid(agent)
	if said != "" {
		m.Log("  %s: %s", agent, said)
	}
	return said
}

// runnerSaid is runnerWait's sentence, without a log line: what a screen says beside an agent whose wake waits for its runner Mac.
func (m *Manager) runnerSaid(agent string) string {
	if m.Runners == nil {
		return ""
	}
	node, _, ok := term.OnRunner(must(db.Terminal(m.Q, agent)))
	if !ok {
		return ""
	}
	why := m.Runners.WaitFor(agent, node)
	if why == "" {
		return ""
	}
	return "waiting for " + m.Runners.NodeName(node) + ", which has its conversation: " + why
}

// RunnerHeld is whether a wake of agent waits for its runner Mac (runnerWait), asked without a log line: the healer's hold.
func (m *Manager) RunnerHeld(agent string) bool { return m.runnerSaid(agent) != "" }

// StillDrawn is the refusal of a launch that finds a session drawn on the terminal's screen that the process table does not list.
const StillDrawn = "the process table lists no session, but one is drawn on the terminal's screen; typed nothing"

// dropGonePane forgets a runner terminal a launch found gone (its pane or the runner's tmux server), so the next attempt opens a new one
// where placement puts it; the session stays placed on the runner, its conversation there.
func (m *Manager) dropGonePane(agent, wt, why string) bool {
	handle := must(db.Terminal(m.Q, agent))
	if _, _, ok := term.OnRunner(handle); !ok || !(strings.Contains(why, "is not alive") || strings.Contains(why, "no server running")) {
		return false
	}
	check(db.SetTerminal(m.Q, agent, "", wt))
	check(db.CloseAgentTerminal(m.Q, handle))
	must(db.AddEvent(m.Q, agent, "terminal_gone", db.KV{K: "handle", V: handle}, db.KV{K: "why", V: textsafe.Cut(why, 160)}))
	return true
}
