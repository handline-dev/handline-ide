package compose

import (
	"fmt"
	"strconv"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// loginLifted is the cursor holding the id of the failed turn a lift has passed. That turn stays the agent's last event
// until it is prompted again, and without this it would stall the account a second time.
func loginLifted(agent string) string { return "login_lifted_event:" + agent }

type loginRecovery struct {
	accounts team.Accounts
	nodes    *nodes.Registry
}

func (p *Parts) resumeAfterLogin(env *supervisor.Env, q db.Q, agent string) (bool, error) {
	const prompt = "Your login works again. Carry on with what your last turn was doing."
	if p.chatSession(agent) {
		return env.TypeNotice(q, agent, prompt)
	}
	const bracketedPaste, requireEmpty = false, true
	err := p.typeMessage(agent, prompt, bracketedPaste, requireEmpty)
	return err == nil, err
}

func (l loginRecovery) failure(q db.Q, agent, acct string) (handoff.Failure, bool) {
	failure, ok, err := handoff.LastFailure(q, agent, acct)
	if err != nil || !ok {
		return failure, false
	}
	if failure.RunnerLogin() {
		if l.nodes == nil {
			return failure, false
		}
		node, err := l.nodes.SessionNode(agent)
		return failure, err == nil && node == failure.LoginNode
	}
	return failure, true
}

// lifted is whether a lift has passed a failure on acct: the agent's lift cursor or a login since on its device.
func (l loginRecovery) lifted(q db.Q, agent, acct string, f handoff.Failure) bool {
	cursor, _ := db.Cursor(q, loginLifted(agent))
	if f.ID <= cursor {
		return true
	}
	if f.RunnerLogin() {
		return l.nodes != nil && l.nodes.LoginRecovered(f.LoginNode, acct, f.LoginFolder, f.ID)
	}
	return l.accounts.LoggedInSince(acct, f.TS)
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
func (l loginRecovery) ports(ended, paused func(acct string) string) tick.Login {
	accounts := l.accounts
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
		Failed: func(q db.Q, agent, acct string) (string, string, int64, map[string]string, bool) {
			f, ok := l.failure(q, agent, acct)
			if !ok || l.lifted(q, agent, acct, f) {
				return "", "", 0, nil, false
			}
			var facts map[string]string
			if f.RunnerLogin() {
				facts = map[string]string{"login_node": f.LoginNode, "login_folder": f.LoginFolder, "failure_event": strconv.FormatInt(f.ID, 10)}
			}
			return f.Error, f.Details, f.TS, facts, true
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
func (l loginRecovery) lift(roomFor func(q db.Q, agent, acct string) bool, resume func(db.Q, string) bool) func(db.Q, string, *db.AgentState, *[]string) {
	accounts := l.accounts
	return func(q db.Q, agent string, row *db.AgentState, actions *[]string) {
		if row.State != states.Stalled || verdict.ParseStuckKind(row.StopKind.String) != verdict.StuckLogin {
			return
		}
		acct, _ := team.CurrentAccount(q, agent)
		if acct != "" && (stalled(q, accounts, acct) != nil || refusedOn(q, accounts.Home, agent, acct) != "" && !roomFor(q, agent, acct)) {
			return
		}
		facts := row.StopFactsMap()
		failure, failed := l.failure(q, agent, acct)
		failureID := failure.ID
		if node := facts["login_node"]; node != "" {
			var err error
			failureID, err = strconv.ParseInt(facts["failure_event"], 10, 64)
			if err != nil || failureID <= 0 || l.nodes == nil || !l.nodes.LoginRecovered(node, acct, facts["login_folder"], failureID) {
				return
			}
		}
		cursor, err := db.Cursor(q, loginLifted(agent))
		if err != nil {
			return
		}
		if failureID > cursor {
			// A successful turn on a local account can end the stall, while this agent's own failed turn still needs to resume.
			ownFailure := (failed || failure.LoginNode == "") && failure.ID == failureID && failure.Error != "" &&
				(&team.Stall{Error: failure.Error}).LoginExpired()
			// Claude is the vendor whose hooks report an authentication failure on StopFailure.
			if resume != nil && ownFailure && team.AccountVendor(accounts.Home, acct) == team.DefaultVendor && !resume(q, agent) {
				return
			}
			if err := db.SetCursor(q, loginLifted(agent), failureID); err != nil {
				return
			}
		}
		if acct == "" {
			acct = "its account"
		}
		if row.ClosedAt.Valid && row.ClosedAt.Int64 != 0 {
			// No session to end the stop: its next try is due now, and only a start that took ends it.
			if err := db.RetryNow(q, agent, acct+" is usable again; tried again"); err != nil {
				return
			}
			*actions = append(*actions, fmt.Sprintf("%s: STALLED -> QUEUED (%s usable again)", agent, acct))
			return
		}
		if err := db.SetAgentState(q, agent, states.Idle, 0, acct+" is usable again; the stall is lifted"); err != nil {
			return
		}
		if _, err := db.Started(q, agent); err != nil { // its login is back and its session runs: the stop is over
			return
		}
		*actions = append(*actions, fmt.Sprintf("%s: STALLED -> IDLE (%s usable again)", agent, acct))
	}
}
