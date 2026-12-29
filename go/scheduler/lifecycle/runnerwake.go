package lifecycle

import (
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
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
	if m.Runners.IsOff(agent, node) {
		task := must(team.TaskPlaceOf(m.Q, agent))
		if task.Device == node {
			return "waiting for " + m.Runners.NodeName(node) + ", which has its conversation: it is set to Off"
		}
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

// goneOpts say how leaveGoneSession goes: ClearTask lets go of the machine the task kept; Force cuts a turn of a session on a machine set to Off.
type goneOpts struct{ ClearTask, Force bool }

// leaveGoneSession forgets the session of agent whose runner is set to Off or offline, which cannot be asked to end it, so the agent starts
// again where placement puts it. The runner ends the orphan when it is heard again, and the board no longer takes its word for agent. Its
// conversation stays there, unresumed; the handoff record and the task carry the context. A restart a person asked for (ClearTask) also lets
// go of the machine its task kept, as taking the task over does; the task itself stays with the agent. Whether it forgot one.
func (m *Manager) leaveGoneSession(agent string, st SessionStatus, o goneOpts) bool {
	if m.Runners == nil {
		return false
	}
	handle := must(db.Terminal(m.Q, agent))
	node, _, ok := term.OnRunner(handle)
	if !ok {
		return false
	}
	gone := m.Runners.Gone(node)
	if gone == "" {
		return false
	}
	if gone != "offline" && !o.Force && m.agentState(agent).Busy() {
		return false // set to Off but still answering: its turn is not cut without --force
	}
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false
	}
	defer release()
	if must(db.Terminal(m.Q, agent)) != handle {
		return false // its session changed meanwhile
	}
	m.Log("  %s: %s is %s, so its session is forgotten and it starts where placement puts it", agent, m.Runners.NodeName(node), gone)
	check(m.Runners.DropSession(agent, node))
	m.recordUnlessKept(agent, st.SessionID, "session on a machine that is gone")
	if o.ClearTask {
		if task := must(db.DoingTask(m.Q, agent)); task != 0 {
			check(workrefs.Release(m.Q, task, node, m.now())) // its next session starts at the copy the main computer holds
		}
	}
	row := must(db.GetAgentState(m.Q, agent))
	check(db.SetTerminal(m.Q, agent, "", row.Worktree.String)) // its folder is kept: the wake starts in it, or takes a desk
	check(db.CloseAgentTerminal(m.Q, handle))
	check(db.SetResume(m.Q, agent, "")) // its conversation is on the machine that is gone
	if !isClosed(row) {
		check(db.SetClosed(m.Q, agent, ""))
		check(db.SetAgentState(m.Q, agent, states.Idle, 0, "its machine is "+gone))
	}
	must(db.AddEvent(m.Q, agent, "terminal_gone", db.KV{K: "handle", V: handle}, db.KV{K: "why", V: "its machine is " + gone}))
	return true
}
