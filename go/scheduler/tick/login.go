package tick

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/textsafe"
)

// CreditsStall is the move off an account that cannot run the agent's model for want of usage credits, and the cause a hold for it keeps
// in its facts when no account can.
const CreditsStall = "credits"

// loginStallWords is the sentence in the detail of the stall raised for an account that cannot be left. The stall's kind is verdict.StuckLogin;
// the words are for people only.
const loginStallWords = "no other account can take it"

// RepeatN is how many StopFailures of one error the rules below do not name, on one account with no Stop between, stall it. The worst
// run of a service-side error on one account seen live is 3 (server_error), and one wake can fail twice in a second.
const RepeatN = 4

// passing are the errors that never stall an account: rate_limit has the limit path, server_error and overloaded hit every account alike, and
// invalid_request and max_output_tokens are the turn's own, and model_not_found stops its own agent. Any other error stalls the account once it repeats RepeatN times.
var passing = map[string]bool{"rate_limit": true, "server_error": true, "overloaded": true, "invalid_request": true, "max_output_tokens": true,
	verdict.ModelNotFound: true}

// Login moves agents off an account that cannot be used, for every error that makes an account unusable: the CLI's own StopFailure
// is the witness, so a structured session needs no terminal. A zero Login does nothing.
type Login struct {
	// Replacement picks a usable account with room for this agent, excluding its failed login if given.
	Replacement func(agent, exclude string) string
	// NoRoomWake reports a wake refused for lack of an account during this stop.
	NoRoomWake func(agent string, since int64) bool
	// Stalled is the account's stall: why, the error that stalled it, and whether it is there.
	Stalled func(q db.Q, acct string) (why, errType string, ok bool)
	// Failed is the StopFailure the agent's last turn ended on at acct that no lift has passed. Facts identify a device-local hold.
	Failed func(q db.Q, agent, acct string) (errType, details string, at int64, facts map[string]string, ok bool)
	// Repeats is how many StopFailures on errType acct has had that no lift has passed.
	Repeats func(q db.Q, acct, errType string) int
	// Stall stalls the account and records the event for it, stamped at (the second of the failure, so a login made since ends it);
	// false when the account is already stalled (the first sighting stands).
	Stall func(q db.Q, agent, acct, errType, why string, at int64) bool
	// Relogin takes an agent whose turn was refused because its session still runs on a login a later one replaced; false for any
	// other.
	Relogin func(q db.Q, agent, acct string) bool
	// Ended is why the account's month cycle is over, "" while it is not: its agents leave it as they leave a stalled one.
	Ended func(acct string) string
	// Paused is why the founder paused the account, "" while it is not: its agents leave it as they leave an ended one.
	Paused func(acct string) string
	// Refused is agent's model when acct cannot run it for want of usage credits, "" when it can: the agent leaves the account as it
	// leaves a stalled one, for an account that can.
	Refused func(q db.Q, agent, acct string) string
}

// loginExpired moves an agent with a live session off a stalled, ended or paused account, or one that cannot run its model,
// level-triggered on the account's stall or end. True when the agent was dealt with and the tick has nothing more to do for it.
func (t *Tick) loginExpired(agent string, row *db.AgentState, acct string, actions *[]string) bool {
	l := t.Login
	if l.Stalled == nil || acct == "" || row == nil || row.Closed() || !t.Host.SessionAlive(agent) ||
		(row.State != states.Running && row.State != states.Idle && row.State != states.Queued) {
		return false
	}
	why, errType, stalled := l.Stalled(t.Q, acct)
	if !stalled && l.Relogin != nil && !t.Host.MidTurn(agent) && l.Relogin(t.Q, agent, acct) {
		*actions = append(*actions, fmt.Sprintf("%s: STALLED, its session is on a replaced login of %s", agent, acct))
		return true
	}
	ended, paused := "", ""
	if !stalled && l.Ended != nil {
		ended = l.Ended(acct)
	}
	if !stalled && ended == "" && l.Paused != nil {
		paused = l.Paused(acct)
	}
	refused := ""
	var facts map[string]string
	if !stalled && ended == "" && paused == "" && l.Refused != nil && !t.Host.MidTurn(agent) { // a running turn says it can
		refused = l.Refused(t.Q, agent, acct)
	}
	if !stalled && ended == "" && paused == "" && refused == "" {
		var details string
		var at int64
		var failed bool
		if errType, details, at, facts, failed = l.Failed(t.Q, agent, acct); !failed || passing[errType] {
			return false
		}
		if details != "" {
			details = ": " + details
		}
		why = fmt.Sprintf("%s's turn ended on %s%s", agent, errType, details)
		if !team.Unusable(errType) {
			n := l.Repeats(t.Q, acct, errType)
			if n < RepeatN {
				return false
			}
			why += fmt.Sprintf(" (%d times on %s with no Stop between)", n, t.Usage.Label(acct))
		}
		if facts == nil && l.Stall(t.Q, agent, acct, errType, why, at) {
			t.logf("  %s: STALLED (%s), no launch lands on it", acct, why)
		}
	}
	// A stalled account's turn has already failed, so its agents go at once; an ended one still answers, so a turn in flight finishes first.
	word, kind := team.StallWord(errType), "login"
	if ended != "" {
		word, why, kind = "subscription ended", ended, "ended"
	}
	if paused != "" {
		word, why, kind = "paused", paused, "paused"
	}
	if refused != "" {
		word, why, kind = "cannot run "+refused+" without usage credits", "the API refused its turn for want of usage credits", CreditsStall
	}
	dest, noMove := t.Handoff.MovePlan(t.Q, agent, kind)
	if dest == "" && paused != "" {
		t.noRoom(acct, "paused", noMove)
		return false
	}
	if dest == "" && ended != "" {
		// An ended account that still answers is better than none: the agent stays on it until another has room.
		t.noRoom(acct, "ended", noMove)
		return false
	}
	if dest == "" {
		// The reconciler watches for this login to return. The tick watches for another account to take the agent.
		name := t.Usage.Label(acct)
		detail := fmt.Sprintf("%s on %s and %s (%s) - log %s in, or wake it, in the app's AI accounts page", word, name, loginStallWords, noMove, name)
		if refused != "" {
			detail = fmt.Sprintf("%s on %s and %s (%s)", word, name, loginStallWords, noMove)
			facts = map[string]string{"cause": CreditsStall, "model": refused, "account": acct, "why": noMove}
		}
		_, _, err := sessionstate.Failed(t.Q, agent, sessionstate.Cause{Kind: verdict.StuckLogin, What: textsafe.Cut(detail, 300), Facts: facts})
		check(err)
		if refused == "" && !(&team.Stall{Error: errType}).LoginExpired() {
			t.noRoom(acct, "login", noMove)
		}
		*actions = append(*actions, fmt.Sprintf("%s: STALLED, %s on %s", agent, word, name))
		t.logf("  %s: %s", agent, detail)
		return true
	}
	ok := t.Handoff.PerformHandoff(t.Q, agent, Trigger{true, kind, fmt.Sprintf("%s on %s: %s", word, t.Usage.Label(acct), why)}, dest)
	suffix := ""
	if !ok {
		suffix = " -> degraded"
	}
	*actions = append(*actions, fmt.Sprintf("%s: handoff (%s)%s", agent, kind, suffix))
	return true
}

// noRoom keeps, on acct's warning to the founder, that no other account can take its agents (kind: login, ended or paused) and why.
func (t *Tick) noRoom(acct, kind, room string) {
	check(db.SetNoRoom(t.Q, acct, db.NoRoom{Since: t.Now(), Kind: kind, Room: room}))
}

// noRoomOver clears each account's no-room row once it is over: the account is no longer stalled, ended or paused, or no open agent is on it.
func (t *Tick) noRoomOver() error {
	l := t.Login
	if l.Stalled == nil {
		return nil
	}
	rows, err := db.NoRooms(t.Q)
	if err != nil {
		return err
	}
	for acct, room := range rows {
		_, errType, stalled := l.Stalled(t.Q, acct)
		held := stalled || (l.Ended != nil && l.Ended(acct) != "") || (l.Paused != nil && l.Paused(acct) != "")
		if room.Kind == "login" && stalled && (&team.Stall{Error: errType}).LoginExpired() {
			held = false
		}
		if held {
			// Only an agent still waiting to move counts: a closed one keeps its account and moves nowhere.
			if err := t.Q.QueryRow("SELECT EXISTS(SELECT 1 FROM agent_state WHERE account = ? AND COALESCE(closed_at, 0) = 0 AND state IN (?, ?, ?, ?))",
				acct, states.Running, states.Idle, states.Queued, states.Stalled).Scan(&held); err != nil {
				return err
			}
		}
		if !held {
			if err := db.ClearNoRoom(t.Q, acct); err != nil {
				return err
			}
			t.logf("  %s: its agents have room again", acct)
		}
	}
	return nil
}
