package prompts

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// prompt.answer: a person's answer to a question an agent's call is waiting on. An answer names the prompt by its id, the row's
// fingerprint, and reaches that row alone. A row already answered or gone is refused as prompt_settled, with how it ended.

// Register adds prompt.answer and permission.ask. An answer may wait for its row's call (takeBack), so neither holds up the
// connection's other calls.
func Register(s *rpc.Server, e *Env) {
	s.Register("prompt.answer", rpc.Method{Waits: true, Session: true, Handler: e.answer})
	s.Register("permission.ask", rpc.Method{Waits: true, Handler: e.permissionAsk})
}

func bad(msg, field string) error { return rpc.BadRequestError(msg, field, rpc.InvalidParams) }

func (e *Env) agentNamed(params map[string]any) (string, error) {
	name, _ := params["agent"].(string)
	if name == "" {
		return "", bad("agent is a name", "agent")
	}
	for _, n := range paths.ListAgents(e.Home) {
		if n == name {
			return name, nil
		}
	}
	err := rpc.NotFoundError("no such agent: " + name)
	err.Data = map[string]any{"what": "agent", "name": name}
	return "", err
}

// answerFor is what Answer takes for choice on this block: allow or deny, the two a permission question offers, and always when it
// offers a grant or a rule; a question's option keys or text (questionChoice); bad_request for anything else.
func (e *Env) answerFor(b *Block, choice any) (Choice, error) {
	if b.Waits() && b.Kind == "question" {
		return e.questionChoice(b, choice)
	}
	c, _ := choice.(string)
	offers := "allow, deny"
	if b.Grant() != nil || e.hooks.rule(b.ID) != "" || e.hooks.keep(b.ID) != nil {
		offers += ", " + AlwaysKey
	}
	if !b.Waits() || !slices.Contains(strings.Split(offers, ", "), c) {
		return Choice{}, bad(fmt.Sprintf("this prompt offers %s, not %s", offers, quote(fmt.Sprint(choice))), "choice")
	}
	return Choice{Yes: c != "deny", Always: c == AlwaysKey}, nil
}

func quote(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	s = strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`, "\t", `\t`).Replace(s)
	if q == "'" {
		s = strings.ReplaceAll(s, "'", `\'`)
	}
	return q + s + q
}

func (e *Env) answer(c *rpc.Conn, params map[string]any) (any, error) {
	prompt, _ := params["prompt"].(string)
	if prompt == "" {
		return nil, bad("prompt is the id of the prompt the caller saw", "prompt")
	}
	choice := params["choice"]
	switch ch := choice.(type) {
	case []any:
		for _, k := range ch {
			if _, ok := k.(string); !ok {
				return nil, bad("choice is an array of option keys", "choice")
			}
		}
	case string, map[string]any:
	default:
		return nil, bad("choice is an option key, or {text} with the text", "choice")
	}
	name, err := e.agentNamed(params)
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		block, err := e.awaited(c, name, prompt)
		if err != nil {
			return nil, err
		}
		pick, err := e.answerFor(block, choice)
		if err != nil {
			return nil, err
		}
		if pick.Always && !c.Caller.Allows("owner") { // it is a grant, and only the owner grants (access.grant)
			return nil, rpc.Refused("only the owner can allow always: it keeps a grant or a rule for the agent's every session", "role", "")
		}
		if note, has := params["note"]; has {
			text, ok := note.(string)
			if !ok || !block.Waits() || block.Kind == "question" || pick.Yes {
				return nil, bad("note is a deny's reason, for a permission question a call waits on", "note")
			}
			pick.Note = strings.TrimSpace(text)
		}
		pick.By, _ = c.Caller.Info["name"].(string)
		pick.Who = c.Caller.Actor()
		res, err, again := e.deliver(block, pick)
		if !again || try > 0 {
			return res, err
		}
	}
}

// deliver hands pick to the call waiting on block. again is that the call went meanwhile and left the row open for the call that asks
// again (a Chat reader dropped): the answer waits for that one as for any row no call has yet.
func (e *Env) deliver(block *Block, pick Choice) (res any, err error, again bool) {
	e.answering.Lock()
	defer e.answering.Unlock()
	ok, said := e.Answer(block.ID, pick)
	if ok {
		return map[string]any{"accepted": true, "said": said}, nil, false
	}
	now, err := e.get(block.ID)
	switch {
	case err != nil:
		return nil, err, false
	case now != nil && now.Settled():
		return nil, settledError(now), false
	case now != nil && !now.GoneAt.Valid && now.Waits():
		return nil, rpc.Refused(said, "", ""), true
	}
	return nil, rpc.Refused(said, "", ""), false
}

// awaited is agent's row named prompt once a call waits on it. A row open with no call yet (this daemon just started, and the call
// that asks again has not taken it back) is waited for, TakeBack at most; a row no call takes back by then closes as Withdrawn. A row
// answered or gone is the prompt_settled refusal, one whose call's hour ran out is refused (its terminal answers it), and one never raised
// is not_found.
func (e *Env) awaited(c *rpc.Conn, agent, prompt string) (*Block, error) {
	wait := e.TakeBack
	if wait == 0 {
		wait = StaleS * time.Second
	}
	deadline := time.Now().Add(wait)
	for {
		b, err := e.named(agent, prompt)
		switch {
		case err != nil:
			return nil, err
		case b == nil:
			return nil, rpc.NotFoundError("no prompt " + prompt + " of " + addr.Ref(agent))
		case b.Settled():
			return nil, settledError(b)
		case !b.Answerable:
			return nil, rpc.Refused(addr.Ref(agent)+": its call no longer waits - answer it in its terminal", "", "")
		case !b.Waits() || e.hooks.waiting(b.ID):
			return b, nil
		case !time.Now().Before(deadline):
			e.hooks.unlessWaited(b.ID, func() { err = e.closeRow(b.ID, e.now().Unix(), Withdrawn) })
			if err != nil {
				return nil, err
			}
			e.changed(agent)
			continue // closed, or taken back at the last moment
		}
		select {
		case <-c.Done():
			return nil, rpc.Refused("the connection closed while the prompt waited for its call; nothing was sent", "", "")
		case <-time.After(takeBackPoll):
		}
	}
}

// takeBackPoll is how often an answer looks for its row's call taking it back.
const takeBackPoll = 100 * time.Millisecond
