package wsmove

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/outcome"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/protocol/rpc"
)

// preflight is every check a move can make before an agent is held or stopped, so a refusal costs the project nothing: each agent can
// start on the target (a login for one of its accounts, its CLI), the source can plan the project, and the target can take it.
func (m *Mover) preflight(w team.MovingWorkspace, to, toName string, src, dst projectdir.Remote, folders []string) error {
	nothing := ", so " + w.Name + " did not move and nothing was stopped."
	agents, err := m.agentsOf(w.ID)
	if err != nil {
		return err
	}
	if m.AgentWait != nil {
		for _, a := range agents {
			if why := m.AgentWait(a, to); why != "" {
				return rpc.Refused(fmt.Sprintf("%s could not start on %s: %s%s", m.agentName(a), toName, why, nothing), "state", "")
			}
		}
	}
	if err := projectdir.Preflight(src, dst, folders); err != nil {
		return rpc.Refused(fmt.Sprintf("%s cannot move to %s: %v%s", w.Name, toName, err, nothing), "state", "")
	}
	return nil
}

// letGo waits until no agent of w has a turn running, closing each session at its prompt and letting each agent go from the machine
// its last session ran on; past the wait it refuses, naming those still in a turn.
func (m *Mover) letGo(w team.MovingWorkspace) error {
	agents, err := m.agentsOf(w.ID)
	if err != nil {
		return err
	}
	wait, poll := m.Wait, m.Poll
	if wait == 0 {
		wait = outcome.Limit
	}
	if poll == 0 {
		poll = time.Second
	}
	deadline := m.now().Add(wait)
	all := int64(len(agents))
	var stop *stopping // set once the owner said Move now
	for {
		if m.board().Cancelled(w.ID) {
			return m.cancelled(w.Name)
		}
		s, ok := m.Sessions()
		if !ok {
			return rpc.Refused("the daemon is still starting: move "+w.Name+" again in a moment.", "state", "")
		}
		if stop == nil && m.nowAsked(w.ID) {
			stop = newStopping()
			m.stage(w.ID, movestate.Stop)
			deadline = m.now().Add(wait)
		}
		var busy []string
		var blocked []string // each blocker as it is: a turn, background work, a prompt waiting for a person
		for _, a := range agents {
			if s.Alive(a) {
				if !s.Idle(a) {
					if stop != nil {
						m.stopTurn(w.Name, w.ID, a, stop)
					}
					busy = append(busy, a)
					blocked = append(blocked, m.agentName(a)+" still "+m.blocker(s, a))
					continue
				}
				if stop != nil && !stop.pressed[a].IsZero() && m.noteDue(s, a, stop) {
					busy = append(busy, a)
					blocked = append(blocked, m.agentName(a)+" is writing its handoff note")
					continue
				}
				if ok, said := s.Close(a); !ok {
					m.log("wsmove: %s: %s not closed yet: %s", w.Name, a, said)
					busy = append(busy, a)
					blocked = append(blocked, m.agentName(a)+" is not closed yet: "+said)
					continue
				}
				if stop != nil && !stop.pressed[a].IsZero() {
					m.closedForMove(w.ID, a)
				}
			}
			if ok, said := s.LetGo(a); !ok {
				m.log("wsmove: %s: %s not let go yet: %s", w.Name, a, said)
				busy = append(busy, a)
				blocked = append(blocked, m.agentName(a)+" is not let go yet: "+said)
			}
		}
		names := make([]string, len(busy))
		for i, a := range busy {
			names[i] = m.agentName(a)
		}
		m.board().Waiting(w.ID, all-int64(len(busy)), all, names)
		m.record(w.ID, all-int64(len(busy)), all)
		if len(busy) == 0 {
			return nil
		}
		if m.board().Cancelled(w.ID) {
			return m.cancelled(w.Name)
		}
		if !m.now().Before(deadline) {
			return rpc.Refused(fmt.Sprintf("%s after %s, so %s did not move; move it again once that ends.",
				strings.Join(blocked, ", "), minutes(wait), w.Name), "state", "")
		}
		agents = busy
		time.Sleep(poll)
	}
}

// blocker is what holds agent's session from closing, in words that follow "still": "in a turn" unless the session says better.
func (m *Mover) blocker(s Sessions, agent string) string {
	if s.Blocker != nil {
		if why := s.Blocker(agent); why != "" {
			return why
		}
	}
	return "in a turn"
}
