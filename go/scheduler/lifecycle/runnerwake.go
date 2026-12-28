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

// leaveOffRunner starts a closed agent whose terminal is on a runner set to Off fresh where placement puts it: Off is the person's word that
// nothing new starts there, so no wake waits for it. The old conversation stays on that Mac, unresumed; the task's brief, comments and the
// handoff carry the context. It returns the row as it now reads.
func (m *Manager) leaveOffRunner(agent string, row *db.AgentState, wt string) *db.AgentState {
	if m.Runners == nil {
		return row
	}
	handle := must(db.Terminal(m.Q, agent))
	node, _, ok := term.OnRunner(handle)
	if !ok || !m.Runners.IsOff(agent, node) {
		return row
	}
	m.Log("  %s: %s is set to Off, so it starts fresh where placement puts it", agent, m.Runners.NodeName(node))
	if row.ResumeSession.String != "" {
		m.freshFrom(agent, row.ResumeSession.String)
	}
	check(db.SetTerminal(m.Q, agent, "", wt))
	check(db.CloseAgentTerminal(m.Q, handle))
	must(db.AddEvent(m.Q, agent, "terminal_gone", db.KV{K: "handle", V: handle}, db.KV{K: "why", V: "its machine is set to Off"}))
	return must(db.GetAgentState(m.Q, agent))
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
