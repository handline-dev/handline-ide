package reads

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// agent.strip is the line under an agent's chat header. The cache's end comes from the stored agent view; the account from the agent's row; the model and the context figures from Context.

func (e *Env) agentStrip(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := e.chatAgent(params, true)
	if err != nil {
		return nil, err
	}
	seat, err := e.viewSeat(c, name)
	if err != nil {
		return nil, err
	}
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	raw, err := e.viewOf(seat, stored, nil)
	if err != nil {
		return nil, err
	}
	var view struct {
		CacheUntil *string `json:"cache_until"`
	}
	if err := json.Unmarshal(raw, &view); err != nil {
		return nil, err
	}
	row, err := queryOne(e.DB, "SELECT account FROM agent_state WHERE agent = ?", seat)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"agent": name, "model": nil, "account": nil, "ctx_pct": nil, "ctx_used": nil, "ctx_limit": nil,
		"cache_left_s": nil}
	if view.CacheUntil != nil {
		if until, err := time.Parse("2006-01-02T15:04:05Z", *view.CacheUntil); err == nil {
			out["cache_left_s"] = until.Unix() - time.Now().Unix()
		}
	}
	account := ""
	if row != nil {
		account = row.str("account")
	}
	if account == "" {
		return out, nil
	}
	out["account"] = account
	if e.Context == nil {
		return out, nil
	}
	model, pct, used, limit := e.Context(seat, account)
	if model != "" {
		out["model"] = model
	}
	if used != nil {
		out["ctx_used"] = *used
	}
	if pct != nil {
		out["ctx_pct"] = *pct
	}
	if limit > 0 {
		out["ctx_limit"] = limit
	}
	return out, nil
}
