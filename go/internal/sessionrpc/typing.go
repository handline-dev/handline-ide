package sessionrpc

import (
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// input.take and release, and Esc: what a person at a terminal does beside typing (terminal.input).

// RegisterTyping adds input.take and release, and the agent.jobs calls when the Env has the terminal
// to type at. They stand on their own: the daemon that serves them needs no structured sessions.
func RegisterTyping(s *rpc.Server, e *Env) {
	if e.Holds == nil {
		return
	}
	s.Register("input.take", rpc.Method{Session: true, Handler: e.take})
	s.Register("input.release", rpc.Method{Session: true, Handler: e.release})
	if e.Term != nil {
		registerJobs(s, e)
	}
}

func holderKind(c *rpc.Conn) string {
	if c.Caller.Kind == "device" {
		return "device"
	}
	return "person"
}

func callerName(c *rpc.Conn) string {
	n, _ := c.Caller.Info["name"].(string)
	return n
}

// holderGate refuses a call while a person or device other than the caller holds the input. The daemon holding it is a short hold, not a
// refusal.
func (e *Env) holderGate(c *rpc.Conn, agent string) error {
	row, err := e.Holds.Holder(agent)
	if err != nil {
		return err
	}
	if row != nil && row.Name != callerName(c) {
		return rpc.Refused(inputhold.HeldWhy(agent, row.Name), "input_holder", "")
	}
	return nil
}

func (e *Env) take(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	force, err := rpc.OptBool(params, "force")
	if err != nil {
		return nil, err
	}
	if force { // from another person or device; the agent's own turn keeps the terminal lock, which typing still waits on
		if err := e.Holds.Seize(agent, holderKind(c), callerName(c)); err != nil {
			return nil, err
		}
	} else if err := e.takeFree(c, agent); err != nil {
		return nil, err
	}
	view, err := e.Holds.View(agent)
	if err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "said": addr.Ref(agent) + ": you hold its input", "holder": view[0]}, nil
}

// takeFree takes agent's input unless a person or device other than the caller holds it.
func (e *Env) takeFree(c *rpc.Conn, agent string) error {
	if err := e.holderGate(c, agent); err != nil {
		return err
	}
	won, err := e.Holds.Take(agent, holderKind(c), callerName(c))
	if err != nil {
		return err
	}
	if !won { // another took it first
		if err := e.holderGate(c, agent); err != nil {
			return err
		}
		return rpc.Refused(addr.Ref(agent)+"'s terminal was taken by someone else", "input_holder", "")
	}
	return nil
}

func (e *Env) release(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	row, err := e.Holds.Holder(agent)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return map[string]any{"accepted": true, "said": addr.Ref(agent) + ": the daemon already holds its input"}, nil
	}
	if err := e.holderGate(c, agent); err != nil { // only its holder gives it back
		return nil, err
	}
	if err := e.Holds.Release(agent); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "said": addr.Ref(agent) + ": its input is the daemon's again"}, nil
}

// act takes the lock, passes the gates, sends with send(handle), and leaves the marker of a control call.
func (e *Env) act(c *rpc.Conn, name string, params map[string]any, wall bool, send func(handle string) (bool, string)) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	hold := lock.TakeTerminal(e.Home, agent)
	if hold == nil {
		return nil, rpc.Refused(addr.Ref(agent)+": "+TypingElsewhere, "terminal_lock", "")
	}
	defer hold.Release()
	if err := e.holderGate(c, agent); err != nil {
		return nil, err
	}
	handle, err := db.Terminal(e.DB, agent)
	if err != nil {
		return nil, err
	}
	if handle == "" || !e.Term.Backend.Available() {
		return nil, rpc.Refused(addr.Ref(agent)+" has no terminal", "state", "")
	}
	if wall {
		if e.Wall != nil {
			if why := e.Wall(agent); why != "" {
				return nil, rpc.Refused(why, "wall", "")
			}
		}
		if b := e.Term.ScreenBlocker(handle); b != nil {
			return nil, rpc.Refused(b.Reason()+"; answer it first", "screen_blocker", "")
		}
	}
	if ok, why := send(handle); !ok {
		return nil, rpc.Refused(addr.Ref(agent)+": nothing sent - "+why, "state", "")
	}
	if err := db.SetCursor(e.DB, "typed_at:"+agent, e.now().Unix()); err != nil {
		return nil, err
	}
	if e.Marker != nil {
		e.Marker(agent, "control", c.Caller.ActorInfo(), "")
	}
	if err := e.Holds.Touch(agent, callerName(c)); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true, "said": addr.Ref(agent) + ": " + name + " sent"}, nil
}

// PressEsc presses Esc on agent's own terminal, which interrupts a Claude Code turn: session.interrupt for a terminal agent. Its gates are
// the typing calls': the terminal lock, so it never lands in the middle of something being typed, and someone else's input hold.
// When two reads in a row then show no running turn, Turns closes the turn the Esc was pressed on.
func (e *Env) PressEsc(c *rpc.Conn, agent string) error {
	var mark turns.Mark
	if e.Turns != nil {
		mark = e.Turns.TurnMark(agent)
	}
	handle, err := e.pressEsc(c, agent)
	if err != nil || e.Turns == nil {
		return err
	}
	gone := 0
	for end := time.Now().Add(escSettle); time.Now().Before(end); time.Sleep(escProbe) {
		if shown, ok := e.Term.TurnShown(handle); !ok || shown {
			gone = 0
		} else if gone++; gone == 2 {
			e.Turns.InterruptTurn(agent, mark)
			return nil
		}
	}
	return nil
}

// escSettle is how long PressEsc watches the screen for the turn to end, escProbe how often it looks.
var escSettle, escProbe = 2 * time.Second, 100 * time.Millisecond

func (e *Env) pressEsc(c *rpc.Conn, agent string) (string, error) {
	hold := lock.TakeTerminal(e.Home, agent)
	if hold == nil {
		return "", rpc.Refused(addr.Ref(agent)+": "+TypingElsewhere, "terminal_lock", "")
	}
	defer hold.Release()
	if err := e.holderGate(c, agent); err != nil {
		return "", err
	}
	handle, err := db.Terminal(e.DB, agent)
	if err != nil {
		return "", err
	}
	if handle == "" || !e.Term.Backend.Available() {
		return "", rpc.Refused(addr.Ref(agent)+" has no terminal", "state", "")
	}
	if ok, why := e.Term.Send(handle, term.Escape, false); !ok {
		return "", rpc.Refused(addr.Ref(agent)+": not interrupted: "+textsafe.Cut(why, 200), "state", "")
	}
	return handle, nil
}
