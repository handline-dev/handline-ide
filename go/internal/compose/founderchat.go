package compose

import (
	"errors"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/inputhold"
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

// typeable is "" when the founder's words may be typed at agent now, else why not: its hooks or Codex session record must say where its
// turn is, nothing on its screen may be what a typed line would answer, and no shell may be left
// in place of its session (term.ShellLeft). A person or device holding its input does not stop it: the typing takes the terminal lock,
// so it never lands between someone's keys. A Chat session takes them on its stream like any message, with no screen to read.
func (p *Parts) typeable(agent string) string {
	if p.db != nil {
		handle, _ := db.Terminal(p.db, agent)
		if _, _, remote := term.OnRunner(handle); remote {
			if pending, err := db.HasUnpromptedLaunch(p.db, agent); err != nil || pending && !p.awaitsFirstPrompt(agent) {
				return "its first prompt is not ready"
			}
		}
	}
	if p.chatSession(agent) {
		return ""
	}
	if p.LC == nil || p.LC.term == nil || p.db == nil {
		return "no terminal host"
	}
	if p.turns == nil || p.turns.State(agent) == turns.Unknown && !p.awaitsFirstPrompt(agent) {
		record, account, found := p.terminalSession(agent, p.LC.term.LocalTerminals())
		if found != sessionFound || team.AccountVendor(p.home, account) != codex.Vendor ||
			(record.Status != "idle" && record.Status != "busy") {
			return "its turn is not known from its hooks yet"
		}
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
	const bracketedPaste, requireEmpty = false, false
	return p.typeMessage(agent, text, bracketedPaste, requireEmpty)
}

func (p *Parts) pasteIn(agent, text string) error {
	const bracketedPaste, requireEmpty = true, false
	return p.typeMessage(agent, text, bracketedPaste, requireEmpty)
}

func (p *Parts) typeMessage(agent, text string, paste, requireEmpty bool) error {
	hold := lock.TakeTerminal(p.home, agent)
	if hold == nil {
		return delivery.BeforeWrite(errors.New(sessionrpc.TypingElsewhere))
	}
	defer hold.Release()
	if why := p.typeable(agent); why != "" {
		return delivery.BeforeWrite(errors.New(why))
	}
	handle, err := db.Terminal(p.db, agent)
	if err != nil {
		return delivery.BeforeWrite(err)
	}
	if requireEmpty {
		store := inputhold.Store{DB: p.db}
		holders, err := store.View(agent)
		if err != nil {
			return delivery.BeforeWrite(err)
		}
		if holders[0]["kind"] != "daemon" {
			return delivery.BeforeWrite(errors.New("its terminal input is held"))
		}
		if draft, known := p.LC.term.ComposerOnScreen(handle); !known || draft != "" {
			return delivery.BeforeWrite(errors.New("its composer is not confirmed empty"))
		}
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
