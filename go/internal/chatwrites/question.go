package chatwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
)

// Answerer is the prompts' side of a person's message to an agent that waits on their question (prompts.Env).
type Answerer interface {
	AnswerTyped(agent, text, by, who string) (int64, error)
}

// sendAnswer is a person's plain message to an agent whose open question a call waits on: the words answer it at once, as prompt.answer
// {text} does, rather than wait behind the turn the question keeps running. The message is kept as the person's line, landed and never
// delivered, since the session has the words as the answer, and names the prompt row it answered. handled is false when there was no such
// question, and the message goes the usual way.
func (w *writes) sendAnswer(c *rpc.Conn, agent, body string) (out any, handled bool, err error) {
	if w.answers == nil {
		return nil, false, nil
	}
	by, _ := c.Caller.Info["name"].(string)
	prompt, err := w.answers.AnswerTyped(agent, body, by, c.Caller.Actor())
	if err != nil || prompt == 0 {
		return nil, false, err
	}
	out, err = c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: c.Caller.Actor(), Target: agent, Body: body, Kind: "say", State: "done"})
		if err == nil {
			err = db.MarkLanded(tx, rid)
		}
		if err == nil {
			err = db.SetAnswersPrompt(tx, rid, prompt)
		}
		if err == nil && c.Caller.Role == "owner" {
			err = db.MarkFounderAuthored(tx, rid)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "request": rid, "said": fmt.Sprintf("answered the question %s asked", addr.Ref(agent))}, nil
	})
	return out, true, err
}
