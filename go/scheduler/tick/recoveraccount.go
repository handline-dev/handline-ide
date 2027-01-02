package tick

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
)

// recoverAccount revisits the decision that no account could take this agent. The old login stays blocked.
// A live conversation needs the ordinary handoff, never a prompt sent to the refused account.
func (t *Tick) recoverAccount(a *agentTurn) {
	if t.recovered || t.Login.Replacement == nil || a.row == nil {
		return
	}
	kind := verdict.ParseStuckKind(a.row.StopKind.String)
	if kind != verdict.StuckLogin && kind != verdict.StuckWake {
		return
	}
	q, agent := t.Q, a.agent
	row := must(db.GetAgentState(q, agent)) // settling the terminal may have closed it
	if row == nil || row.State != states.Stalled || row.StopKind != a.row.StopKind || must(db.HasSessionEnd(q, agent)) {
		return
	}
	var exclude, code string
	switch kind {
	case verdict.StuckLogin:
		var held bool
		exclude, code, held = t.blockedLogin(row)
		if !held {
			return
		}
	case verdict.StuckWake:
		if !row.Closed() || t.Login.NoRoomWake == nil || !t.Login.NoRoomWake(agent, row.StopSince.Int64) {
			return
		}
	}
	live := !row.Closed() && t.Host.SessionAlive(agent)
	// A missing observation alone does not prove that a terminal has ended.
	if t.Host.MidTurn(agent) || (!live && !row.Closed() && row.Terminal.String != "") {
		return
	}
	to := t.Login.Replacement(agent, exclude)
	if to == "" || to == exclude {
		return
	}
	if live {
		if running := t.Host.RunningAccount(agent); running != "" && running != exclude {
			return
		}
		why := fmt.Sprintf("%s on %s", team.StallWord(code), t.Usage.Label(exclude))
		// A handoff that degraded must not spend the pass's one recovery on an agent that keeps failing.
		t.recovered = t.handOff(agent, Trigger{true, "login", why}, to, a.actions)
		return
	}
	if kind == verdict.StuckWake && !workedAfterRefusal(q, agent, to, row.StopSince.Int64) {
		return
	}
	changed, err := sessionstate.RetryIf(q, row, "a compatible account has room again", func(tx db.Q) error {
		if !row.Closed() {
			return nil
		}
		end := sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: "starting", StepAt: a.now, Why: "login", AskedBy: "daemon", Next: "fresh", NextAccount: to}
		if _, outcome, err := sessionstate.AskEnd(tx, end, sessionstate.EndNow); err != nil {
			return err
		} else if outcome != sessionstate.EndBegan {
			return fmt.Errorf("session end changed while recovering the account")
		}
		_, err := db.AddEvent(tx, agent, states.MoveOwedKind, db.KV{K: "to", V: to}, db.KV{K: "trigger", V: "login"})
		return err
	})
	check(err)
	if !changed {
		return
	}
	t.recovered = true
	a.act("%s: STALLED -> QUEUED (an account has room again)", agent)
}

// A refused wake gets one fresh try after another session proves the account works. A failed retry needs new evidence.
func workedAfterRefusal(q db.Q, agent, to string, since int64) bool {
	failed, ok := must2(db.LastEventID(q, agent, "wake_failed"))
	if !ok {
		return false
	}
	return must(team.AccountWorkedAfter(q, to, since, failed))
}

// blockedLogin leaves device-local failures to the runner, model holds to the model check,
// and a restored login to the reconciler that resumes the interrupted turn.
func (t *Tick) blockedLogin(row *db.AgentState) (string, string, bool) {
	acct := row.Account.String
	facts := row.StopFactsMap()
	if acct == "" || facts["login_node"] != "" || facts["cause"] == CreditsStall || t.Login.Stalled == nil {
		return "", "", false
	}
	_, code, held := t.Login.Stalled(t.Q, acct)
	return acct, code, held
}
