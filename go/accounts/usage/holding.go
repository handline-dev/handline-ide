package usage

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrows"
)

// An account is held by the agents that have it as their current account with a session open (idle between turns too), and by a woken
// agent's live reservation on it. Active (mid-turn only) cannot tell an account no agent uses from one whose agent is between turns.

// HoldersByAccount is the agents holding each account.
func (e *Env) HoldersByAccount(q db.Q) (map[string][]string, error) {
	rows, err := workrows.Holdings(q, int64(e.now())-WakeReserveS)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for _, r := range rows {
		held := ""
		switch {
		case r.ClosedAt == 0:
			held = r.Account
		case r.Reserved != "":
			held = r.Reserved
		}
		if held != "" {
			out[held] = append(out[held], r.Agent)
		}
	}
	return out, nil
}
