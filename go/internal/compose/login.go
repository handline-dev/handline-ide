package compose

import (
	"fmt"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/handoff"
)

// loginLifted is the cursor holding the id of the failed turn a lift has passed. That turn stays the agent's last event
// until it is prompted again, and without this it would stall the account a second time.
func loginLifted(agent string) string { return "login_lifted_event:" + agent }

// lifted is whether a lift has passed a failure on acct: the agent's lift cursor or a login since.
func lifted(q db.Q, accounts team.Accounts, agent, acct string, f handoff.Failure) bool {
	cursor, _ := db.Cursor(q, loginLifted(agent))
	return f.ID <= cursor || accounts.LoggedInSince(acct, f.TS)
}

// stalled is the account's stall, unless a Stop on the account since it was set says the account works again: that ends it.
func stalled(q db.Q, accounts team.Accounts, acct string) *team.Stall {
	e := accounts.Stalled(acct)
	if e == nil {
		return nil
	}
	var stop int64
	if q.QueryRow("SELECT COALESCE(MAX(ts), 0) FROM events WHERE account = ? AND kind = 'Stop'", acct).Scan(&stop) == nil && float64(stop) >= e.At {
		accounts.ClearStall(acct)
		return nil
	}
	return e
}

// loginPorts is tick.Login over the account stalls, the month cycle's end and the events table.
func loginPorts(accounts team.Accounts, ended, paused func(acct string) string) tick.Login {
	return tick.Login{
		Ended:   ended,
		Paused:  paused,
		Refused: func(q db.Q, agent, acct string) string { return refusedOn(q, accounts.Home, agent, acct) },
		Stalled: func(q db.Q, acct string) (string, string, bool) {
			e := stalled(q, accounts, acct)
			if e == nil {
				return "", "", false
			}
			return e.Why, e.Error, true
		},
		Failed: func(q db.Q, agent, acct string) (string, string, int64, bool) {
			f, ok, err := handoff.LastFailure(q, agent, acct)
			if err != nil || !ok || lifted(q, accounts, agent, acct, f) {
				return "", "", 0, false
			}
			return f.Error, f.Details, f.TS, true
		},
		Repeats: func(q db.Q, acct, errType string) int {
			times, _ := handoff.Failures(q, acct, errType)
			n := 0
			for _, ts := range times {
				if !accounts.LoggedInSince(acct, ts) {
					n++
				}
			}
			return n
		},
		Stall: func(q db.Q, agent, acct, errType, why string, at int64) bool {
			// Stamped at the end of the second the failure is dated in, which is as late as it could have been.
			if first, err := accounts.StallAccount(acct, errType, why, time.Unix(at+1, 0)); err != nil || !first {
				return false
			}
			_, _ = db.AddEventFor(q, agent, acct, "login_expired", db.KV{K: "account", V: acct}, db.KV{K: "error", V: errType}, db.KV{K: "why", V: why})
			return true
		},
	}
}

// refusedOn is agent's model when acct cannot run it for want of usage credits, "" when it can or that cannot be read.
func refusedOn(q db.Q, home, agent, acct string) string {
	if has, err := db.HasRefusals(q, acct); err != nil || !has {
		return ""
	}
	model, err := team.NewRosterOn(q, home).Model(agent)
	if err != nil || model == "" {
		return ""
	}
	if refused, err := db.RefusedBy(q, model); err != nil || !refused[acct] {
		return ""
	}
	return model
}

// liftLogin releases an agent stalled with its account once the account's stall ends. One held because its account cannot run its
// model is released once that ends or another account has room for it (roomFor), and the tick moves it there.
func liftLogin(accounts team.Accounts, roomFor func(q db.Q, agent, acct string) bool) func(db.Q, string, *db.AgentState, *[]string) {
	return func(q db.Q, agent string, row *db.AgentState, actions *[]string) {
		if row.State != states.Stalled || verdict.ParseStuckKind(row.StallKind.String) != verdict.StuckLogin {
			return
		}
		acct, _ := team.CurrentAccount(q, agent)
		if acct != "" && (stalled(q, accounts, acct) != nil || refusedOn(q, accounts.Home, agent, acct) != "" && !roomFor(q, agent, acct)) {
			return
		}
		if f, ok, _ := handoff.LastFailure(q, agent, acct); ok {
			_ = db.SetCursor(q, loginLifted(agent), f.ID)
		}
		if acct == "" {
			acct = "its account"
		}
		_ = db.SetAgentState(q, agent, states.Idle, 0, acct+" is usable again; the stall is lifted")
		*actions = append(*actions, fmt.Sprintf("%s: STALLED -> IDLE (%s usable again)", agent, acct))
	}
}

// loginWatch is the login alert's watch over this machine's logins and the runners' (team.Logins).
func loginWatch(cfg Config) *housekeeping.LoginWatch {
	w := &housekeeping.LoginWatch{Home: cfg.Home}
	if cfg.Nodes != nil {
		w.Runners = cfg.Nodes.LoggedIn
	}
	return w
}
