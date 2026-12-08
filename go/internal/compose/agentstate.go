package compose

import (
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
)

// agentState is the one reading of what agent's session is doing, read fresh at each ask from all its inputs: the hooks' turn (a
// headless session's own word on it first), the session file, and, only when those say its turn has ended, the screen's background work.
// Every question of whether an agent is busy, idle or typeable asks it.
func (p *Parts) agentState(agent string) verdict.State {
	if p.LC == nil || p.LC.term == nil {
		return verdict.Closed
	}
	handle := ""
	if row, err := db.GetAgentState(p.db, agent); err == nil && row != nil {
		handle = row.Terminal.String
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
	turnOver := in.Turn == verdict.TurnIdle || (in.Turn == verdict.TurnUnknown && (in.Status == "idle" || in.Status == "busy"))
	if turnOver && handle != "" && p.LC.term.IdleWithBackground(handle) {
		in.Screen = verdict.ScreenBackground
	}
	return verdict.AgentState(in)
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
	return verdict.TurnUnknown
}
