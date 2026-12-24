package sessionrpc

import (
	"errors"

	"github.com/handline/handline/go/protocol/rpc"
)

// moveNow is agent.move_now: the turn under way is stopped as session.interrupt stops it, and the move runs once the note is in.
func (e *Env) moveNow(c *rpc.Conn, params map[string]any) (any, error) {
	account, _ := params["account"].(string)
	model, err := moveModel(params, account)
	if err != nil {
		return nil, err
	}
	return e.run(c, "agent.move_now", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.MoveNow(call, agent, account, model, func() error {
			if e.InterruptTerminal == nil {
				return errors.New("no terminal to stop it in")
			}
			return e.InterruptTerminal(c, agent)
		}))
	})
}

// moveCancel is agent.move_cancel.
func (e *Env) moveCancel(c *rpc.Conn, params map[string]any) (any, error) {
	return e.run(c, "agent.move_cancel", params, func(call Call, agent string) (map[string]any, error) {
		return done(e.CancelMove(call, agent))
	})
}
