package compose

import (
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// agentState is the one reading of what agent's session is doing, read fresh at each ask from all its inputs: the hooks' turn (a
// headless session's own word on it first), the session file, and, only when those say its turn has ended, the screen's background work.
// Every question of whether an agent is busy, idle or typeable asks it.
func (p *Parts) agentState(agent string) verdict.State {
	if p.LC == nil || p.LC.term == nil {
		return verdict.Closed
	}
	handle, working := "", false
	if row, err := db.GetAgentState(p.db, agent); err == nil && row != nil {
		handle, working = row.Terminal.String, row.State == states.Running
	}
	in := verdict.Input{Turn: p.turnOf(agent, handle)}
	chat := false
	if handle != "" {
		_, chat = p.LC.term.ChatTurn(handle)
	}
	rec, _, found := p.terminalSession(agent, p.LC.term.LocalTerminals())
	switch {
	case found == sessionNone && !chat:
		// No session runs: a turn the hooks still hold open is one whose process went without its end being seen.
		return verdict.Closed
	case found == sessionUnknown || (found == sessionFound && rec.Status == ""):
		in.Status = "unknown" // a process runs, and what it says of itself cannot be read: alive, not idle
	case found == sessionFound:
		in.Status, in.WaitingFor = rec.Status, rec.WaitingFor
	}
	if (in.Status == "unknown" || in.Status == "waiting") && in.Turn == verdict.TurnUnknown && working {
		in.Turn = verdict.TurnWorking // this daemon started mid-turn, and the file does not say the turn is over: what the hooks last recorded
	}
	turnOver := in.Turn == verdict.TurnIdle || (in.Turn == verdict.TurnUnknown && (in.Status == "idle" || in.Status == "busy"))
	if turnOver && handle != "" && p.LC.term.IdleWithBackground(handle) {
		in.Screen = verdict.ScreenBackground
	}
	return verdict.AgentState(in)
}

// midTurn is whether agent's session is in a turn now.
func (p *Parts) midTurn(agent string) bool { return p.agentState(agent).Busy() }

// awaitsFirstPrompt is db.AwaitsFirstPrompt of a session on a runner, false when the record cannot be read. A session here says in its
// own file where it is.
func (p *Parts) awaitsFirstPrompt(agent string) bool {
	if p.db == nil {
		return false
	}
	handle, err := db.Terminal(p.db, agent)
	if err != nil {
		return false
	}
	if _, _, onRunner := term.OnRunner(handle); !onRunner {
		return false
	}
	awaits, err := db.AwaitsFirstPrompt(p.db, agent)
	return err == nil && awaits
}

// turnOf is what agent's turn is said to be: a headless session's own word, else the hooks', unknown when neither has said.
func (p *Parts) turnOf(agent, handle string) verdict.Turn {
	if handle != "" {
		if idle, known := p.LC.term.ChatTurn(handle); known {
			if idle {
				return verdict.TurnIdle
			}
			return verdict.TurnWorking
		}
	}
	if p.turns != nil {
		switch p.turns.State(agent) {
		case turns.Working:
			return verdict.TurnWorking
		case turns.Idle:
			return verdict.TurnIdle
		}
	}
	if p.awaitsFirstPrompt(agent) {
		return verdict.TurnIdle
	}
	return verdict.TurnUnknown
}
