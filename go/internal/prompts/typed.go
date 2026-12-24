package prompts

import (
	"errors"

	"github.com/handline/handline/go/protocol/rpc"
)

// AnswerTyped answers agent's open question with a person's own words, as prompt.answer {text} does, when a call waits on it now (a Chat
// session's stream or the hook); by and who are the person's name and key, kept on the row. It is the row's id, or 0 with nothing sent
// when the open row is anything else: a permission prompt, whose deny is an action and not words, a row no call waits on, or none.
func (e *Env) AnswerTyped(agent, text, by, who string) (int64, error) {
	b, err := e.OpenOf(agent)
	if err != nil || b == nil || b.Kind != "question" || !b.Waits() || !b.Answerable || b.Settled() || !e.hooks.waiting(b.ID) {
		return 0, err
	}
	pick, err := e.questionChoice(b, map[string]any{"text": text})
	if err != nil {
		return 0, nil
	}
	pick.By, pick.Who = by, who
	if _, err, _ := e.deliver(b, pick, nil); err != nil {
		var refused *rpc.Error
		if errors.As(err, &refused) { // the call went or the row settled meanwhile: the words go as a message
			return 0, nil
		}
		return 0, err
	}
	return b.ID, nil
}
