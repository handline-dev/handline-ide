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
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/tick"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/supervisor"
)

const supersededDetail = "its session runs on a login that a later one replaced; restarting it"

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

// superseded is whether f is a local session's login refusal on a config directory a later login replaced: it says nothing about the
// account's login, and only a restart of that session gets it past it.
func (l loginRecovery) superseded(agent, acct string, f handoff.Failure) bool {
	return f.LoginNode == "" && !l.onRunner(agent) && (&team.Stall{Error: f.Error}).LoginExpired() && team.SupersededLogin(l.accounts.Home, acct, f.Transcript)
}

// onRunner is whether agent's session is on another machine, whose logins this one's directories say nothing about.
func (l loginRecovery) onRunner(agent string) bool {
	if l.nodes == nil {
		return false
	}
	node, err := l.nodes.SessionNode(agent)
	return err != nil || node != ""
}

// onSupersededLogin is whether the session agent runs on acct was started on a config directory a later login replaced.
func (l loginRecovery) onSupersededLogin(q db.Q, agent, acct string) bool {
	if l.onRunner(agent) {
		return false
	}
	var latest int64
	transcript := ""
	for _, kind := range []string{"SessionStart", "Stop", "StopFailure"} {
		id, payload, ok, err := db.LastEvent(q, agent, kind)
		if err != nil {
			return false
		}
		if ok && id > latest {
			latest = id
			transcript, _ = payload["transcript_path"].(string)
		}
	}
	// Only a path under acct's own directories can be superseded, so a session of another account says nothing here.
	return team.SupersededLogin(l.accounts.Home, acct, transcript)
}

// relogin marks an agent stalled whose last turn was refused on a replaced login, once per refusal: the lift restarts it.
func (l loginRecovery) relogin(q db.Q, agent, acct string) bool {
	f, ok := l.failure(q, agent, acct)
	if !ok || !l.superseded(agent, acct, f) {
		return false
	}
	if cursor, err := db.Cursor(q, loginLifted(agent)); err != nil || f.ID <= cursor {
		return false
	}
	_, _, err := db.Stop(q, agent, db.Cause{Kind: verdict.StuckLogin, What: supersededDetail})
	return err == nil
}

// withRelogin is ports that also take a session left on a replaced login.
func (l loginRecovery) withRelogin(ports tick.Login) tick.Login {
	ports.Relogin = l.relogin
	return ports
}

// lifted is whether a lift has passed a failure on acct: the agent's lift cursor or a login since on its device.
func (l loginRecovery) lifted(q db.Q, agent, acct string, f handoff.Failure) bool {
	cursor, _ := db.Cursor(q, loginLifted(agent))
	if f.ID <= cursor || l.superseded(agent, acct, f) {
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

// restartStale restarts agent, whose session runs on a login a later one replaced; false when the restart is refused, which is said
// on the agent for the next pass to try again.
func restartStale(q db.Q, agent string, row *db.AgentState, facts map[string]string, restart func(string) (bool, string), actions *[]string) bool {
	ok, why := restart(agent)
	if ok {
		return true
	}
	// Said on the agent, since nothing else would: a close is refused while, for one, work runs behind the prompt.
	detail := textsafe.Cut("its session runs on a login that a later one replaced, and it could not be restarted yet: "+why, 300)
	if row.Detail.String != detail {
		_, _, _ = db.Stop(q, agent, db.Cause{Kind: verdict.StuckLogin, What: detail, Facts: facts})
		*actions = append(*actions, fmt.Sprintf("%s: %s", agent, detail))
	}
	return false
}

// passFailure moves the agent's lift cursor past failure id: a successful turn on a local account can end the stall while this agent's own
// failed turn still needs to resume, which is asked first. False leaves the stall for the next pass.
func (l loginRecovery) passFailure(q db.Q, agent, acct string, id int64, mayResume bool, failure handoff.Failure, failed bool, resume func(db.Q, string) bool) bool {
	ownFailure := (failed || failure.LoginNode == "") && failure.ID == id && failure.Error != "" &&
		(&team.Stall{Error: failure.Error}).LoginExpired()
	// Claude is the vendor whose hooks report an authentication failure on StopFailure.
	if mayResume && ownFailure && team.AccountVendor(l.accounts.Home, acct) == team.DefaultVendor && !resume(q, agent) {
		return false
	}
	return db.SetCursor(q, loginLifted(agent), id) == nil
}

// finishLift ends the stall of an agent whose account is usable again; a restart has put one in the state of its new session, and only one
// still shown stalled is moved.
func finishLift(q db.Q, agent, acct string, closed bool, actions *[]string) {
	if acct == "" {
		acct = "its account"
	}
	if closed {
		// No session to end the stop: its next try is due now, and only a start that took ends it.
		if err := db.RetryNow(q, agent, acct+" is usable again; tried again"); err == nil {
			*actions = append(*actions, fmt.Sprintf("%s: STALLED -> QUEUED (%s usable again)", agent, acct))
		}
		return
	}
	now, err := db.GetAgentState(q, agent)
	if err != nil || now == nil {
		return
	}
	stalled := now.State == states.Stalled
	if _, err := db.Started(q, agent); err != nil { // its login is back and its session runs: the stop is over
		return
	}
	if !stalled {
		*actions = append(*actions, fmt.Sprintf("%s: restarted on the new login of %s", agent, acct))
		return
	}
	if err := db.SetAgentState(q, agent, states.Idle, 0, acct+" is usable again; the stall is lifted"); err != nil {
		return
	}
	*actions = append(*actions, fmt.Sprintf("%s: STALLED -> IDLE (%s usable again)", agent, acct))
}

// liftLogin releases an agent stalled with its account once the account's stall ends. One held because its account cannot run its
// model is released once that ends or another account has room for it (roomFor), and the tick moves it there.
func (l loginRecovery) lift(roomFor func(q db.Q, agent, acct string) bool, resume func(db.Q, string) bool, restart func(string) (bool, string)) func(db.Q, string, *db.AgentState, *[]string) {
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
		if facts["cause"] == lifecycle.NoAccountCause && !roomFor(q, agent, "") {
			return // no account can take it yet
		}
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
		// Typing at a session on a replaced login would only be refused again: it is restarted instead, and the restart's own first
		// prompt tells it to retry. A restart that is refused leaves the stall for the next pass.
		stale := restart != nil && facts["login_node"] == "" && acct != "" && l.onSupersededLogin(q, agent, acct)
		if stale && !restartStale(q, agent, row, facts, restart, actions) {
			return
		}
		if failureID > cursor && !l.passFailure(q, agent, acct, failureID, !stale && resume != nil, failure, failed, resume) {
			return
		}
		finishLift(q, agent, acct, row.ClosedAt.Valid && row.ClosedAt.Int64 != 0, actions)
	}
}
