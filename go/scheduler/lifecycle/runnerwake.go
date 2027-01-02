package lifecycle

import (
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/textsafe"
)

// runnerWait is why a wake of a closed agent waits for the runner Mac its terminal is on, which has its conversation: "" when its terminal
// is not on a runner or that runner can start it now. A wait counts toward no stall, writes nothing, and the next tick asks again.
func (m *Manager) runnerWait(agent string) string {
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

// RunnerHeld is whether a wake of agent waits for its runner Mac (runnerWait): the healer's hold.
func (m *Manager) RunnerHeld(agent string) bool { return m.runnerWait(agent) != "" }

// deviceWait is why the machine a wake of agent would open its session on cannot take it now (Placer.Refuses), "" when it can. A
// terminal it still has is typed into rather than placed; one on a runner is runnerWait's to answer for.
func (m *Manager) deviceWait(agent string) string {
	if m.Refuses == nil || must(db.Terminal(m.Q, agent)) != "" {
		return ""
	}
	return m.Refuses(agent).Text()
}

// StillDrawn is the refusal of a launch that finds a session drawn on the terminal's screen that the process table does not list.
const StillDrawn = "the process table lists no session, but one is drawn on the terminal's screen; typed nothing"

// dropGonePane forgets a runner terminal a launch found gone (its pane or the runner's tmux server), so the next attempt opens a new one
// where placement puts it; agent_state.node still names the runner, its conversation there.
func (m *Manager) dropGonePane(agent, wt, why string) bool {
	handle := must(db.Terminal(m.Q, agent))
	if _, _, ok := term.OnRunner(handle); !ok || !(strings.Contains(why, "is not alive") || strings.Contains(why, "no server running")) {
		return false
	}
	check(sessionstate.Terminal(m.Q, agent, "", wt))
	check(db.CloseAgentTerminal(m.Q, handle))
	must(db.AddEvent(m.Q, agent, "terminal_gone", db.KV{K: "handle", V: handle}, db.KV{K: "why", V: textsafe.Cut(why, 160)}))
	return true
}

// goneOpts say how leaveGoneSession goes: ClearTask lets go of the machine the task kept.
type goneOpts struct{ ClearTask bool }

// leaveGoneSession forgets the session of agent whose runner is offline, which cannot be asked to end it, so the agent starts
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
	if launch := must(db.WakeLaunchOf(m.Q, agent)); launch != nil { // its start is on that machine too: the prompt is owed again
		check(m.returnWakeLaunch(agent, launch.ID))
	}
	m.recordUnlessKept(agent, st.SessionID, "session on a machine that is gone")
	if o.ClearTask {
		if task := must(db.DoingTask(m.Q, agent)); task != 0 {
			check(workrefs.Release(m.Q, task, node, m.now())) // its next session starts at the copy the main computer holds
		}
	}
	row := must(db.GetAgentState(m.Q, agent))
	check(sessionstate.Terminal(m.Q, agent, "", row.Worktree.String)) // its folder is kept: the wake starts in it, or takes a desk
	check(db.CloseAgentTerminal(m.Q, handle))
	check(sessionstate.ForgetConversation(m.Q, agent)) // its conversation is on the machine that is gone
	if !row.Closed() {
		check(sessionstate.MachineGone(m.Q, agent, "its machine is "+gone))
	}
	must(db.AddEvent(m.Q, agent, "terminal_gone", db.KV{K: "handle", V: handle}, db.KV{K: "why", V: "its machine is " + gone}))
	return true
}
