package compose

import (
	"errors"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/kit/lock"
)

// typedOps is the part of the telling that says which messages are the founder's typed words (supervisor.TypedOp).
type typedOps interface {
	TypedOp(q db.Q, agent, op string) bool
}

func (p *Parts) typedOp(agent, op string) bool {
	t, ok := p.tell.(typedOps)
	return ok && p.db != nil && t.TypedOp(p.db, agent, op)
}

// typeable is "" when the founder's words may be typed at agent now, else why not: its hooks must have said where its turn is (idle, or
// mid-turn, where the line is queued into the turn), nothing on its screen may be what a typed line would answer, and no shell may be left
// in place of its session (term.ShellLeft). A person or device holding its input does not stop it: the typing takes the terminal lock,
// so it never lands between someone's keys. A Chat session takes them on its stream like any message, with no screen to read.
func (p *Parts) typeable(agent string) string {
	if p.chatSession(agent) {
		return ""
	}
	if p.turns == nil || p.turns.State(agent) == turns.Unknown {
		return "its turn is not known from its hooks yet"
	}
	if p.LC == nil || p.LC.term == nil || p.db == nil {
		return "no terminal host"
	}
	handle, err := db.Terminal(p.db, agent)
	if err != nil || handle == "" {
		return "it has no terminal"
	}
	if b := p.LC.term.ScreenBlocker(handle); b != nil {
		return b.Reason()
	}
	return p.LC.term.ShellLeft(handle)
}

// typeIn types the founder's words at agent and presses Enter, under the terminal lock a person typing there holds too.
func (p *Parts) typeIn(agent, text string) error {
	const bracketedPaste = false
	return p.typeMessage(agent, text, bracketedPaste)
}

func (p *Parts) pasteIn(agent, text string) error {
	const bracketedPaste = true
	return p.typeMessage(agent, text, bracketedPaste)
}

func (p *Parts) typeMessage(agent, text string, paste bool) error {
	hold := lock.TakeTerminal(p.home, agent)
	if hold == nil {
		return errors.New(sessionrpc.TypingElsewhere)
	}
	defer hold.Release()
	if why := p.typeable(agent); why != "" {
		return errors.New(why)
	}
	handle, err := db.Terminal(p.db, agent)
	if err != nil {
		return err
	}
	var ok bool
	var why string
	if paste {
		ok, why = p.LC.term.Paste(handle, text)
	} else {
		const pressEnter = true
		ok, why = p.LC.term.Send(handle, text, pressEnter)
	}
	if !ok {
		return errors.New(why)
	}
	return nil
}
