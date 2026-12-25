package tick

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// loginWorld is a world whose account "acct" is stalled (or not) and whose agent's last turn did (or did not) end on a refused login.
func loginWorld(t *testing.T, stalled, failed bool) (*Tick, *world, *[]string) {
	failure := ""
	if failed {
		failure = "authentication_failed"
	}
	return failureWorld(t, stalled, failure, 1)
}

// failureWorld is loginWorld with the agent's last turn ended on failure ("" for none), seen repeats times on the account.
func failureWorld(t *testing.T, stalled bool, failure string, repeats int) (*Tick, *world, *[]string) {
	tk, w := newWorld(t)
	setState(t, tk, "a", states.Idle, 0)
	w.reading = &AccountReading{Account: "acct", Source: "recorded"}
	var stalls []string
	tk.Login = Login{
		Stalled: func(db.Q, string) (string, string, bool) { return "was stalled", "", stalled },
		Failed: func(db.Q, string, string) (string, string, int64, map[string]string, bool) {
			return failure, "401", 1000, nil, failure != ""
		},
		Repeats: func(_ db.Q, _, errType string) int {
			if errType != failure {
				t.Fatalf("counted %s", errType)
			}
			return repeats
		},
		Stall: func(_ db.Q, agent, acct, errType, why string, _ int64) bool {
			stalls = append(stalls, acct+" "+errType+" "+why)
			return true
		},
	}
	return tk, w, &stalls
}

func TestAnAuthFailedTurnStallsTheAccountAndMovesTheAgentOff(t *testing.T) {
	tk, w, stalls := loginWorld(t, false, true)
	w.movePlan, w.performOK = "other", true
	actions := supervise(tk, "a")
	if len(*stalls) != 1 || !w.did("handoff a login") || !has(actions, "a: handoff (login)") || has(actions, "degraded") {
		t.Fatalf("%v %v %v", *stalls, w.calls, actions)
	}
}

func TestAStalledAccountMovesItsAgentsWithoutAnotherSighting(t *testing.T) {
	tk, w, stalls := loginWorld(t, true, false)
	w.movePlan, w.performOK = "other", true
	if actions := supervise(tk, "a"); len(*stalls) != 0 || !w.did("handoff a login") || !has(actions, "handoff (login)") {
		t.Fatalf("%v %v %v", *stalls, w.calls, actions)
	}
}

func TestWithNowhereToMoveTheAgentIsStalledForAPerson(t *testing.T) {
	tk, w, _ := loginWorld(t, true, false)
	w.movePlan = ""
	actions := supervise(tk, "a")
	row, _ := db.GetAgentState(tk.Q, "a")
	if w.did("handoff a login") || !has(actions, "a: STALLED, login expired on acct") || row.State != states.Stalled || row.Detail.String == "" {
		t.Fatalf("%v %v %+v", w.calls, actions, row)
	}
}

func TestAnAccountNobodyStalledAndNoRefusedTurnLeavesTheAgentAlone(t *testing.T) {
	tk, w, stalls := loginWorld(t, false, false)
	w.movePlan = "other"
	if actions := supervise(tk, "a"); len(*stalls) != 0 || w.did("handoff a login") || has(actions, "login") {
		t.Fatalf("%v %v %v", *stalls, w.calls, actions)
	}
}

func TestAnAgentOnNoKnownAccountIsNotJudgedForItsLogin(t *testing.T) {
	tk, w, stalls := loginWorld(t, true, true)
	w.reading = nil
	w.movePlan = "other"
	if supervise(tk, "a"); len(*stalls) != 0 || w.did("handoff a login") {
		t.Fatalf("%v %v", *stalls, w.calls)
	}
}

func TestAnAgentWithNoSessionOnAStalledAccountIsLeftToTheStartPath(t *testing.T) {
	tk, w, stalls := loginWorld(t, true, true)
	w.alive["a"], w.movePlan, w.performOK = false, "other", true
	if actions := supervise(tk, "a"); len(*stalls) != 0 || w.did("handoff a login") || has(actions, "login") {
		t.Fatalf("a handoff has nothing to end, and it would return before the start: %v %v %v", *stalls, w.calls, actions)
	}
}

func TestAnOrgThatRefusesOAuthStallsTheAccountAtOnceAndMovesTheAgentOff(t *testing.T) {
	tk, w, stalls := failureWorld(t, false, "oauth_org_not_allowed", 1)
	w.movePlan, w.performOK = "other", true
	actions := supervise(tk, "a")
	if len(*stalls) != 1 || !strings.Contains((*stalls)[0], "acct oauth_org_not_allowed a's turn ended on oauth_org_not_allowed") ||
		!w.did("handoff a login") || !has(actions, "a: handoff (login)") {
		t.Fatalf("%v %v %v", *stalls, w.calls, actions)
	}
}

func TestErrorsThatAreNotTheAccountsNeverStallIt(t *testing.T) {
	for _, e := range []string{"rate_limit", "server_error", "overloaded", "invalid_request", "max_output_tokens"} {
		tk, w, stalls := failureWorld(t, false, e, 50)
		w.movePlan, w.performOK = "other", true
		if actions := supervise(tk, "a"); len(*stalls) != 0 || w.did("handoff a login") || has(actions, "login") {
			t.Errorf("%s: %v %v %v", e, *stalls, w.calls, actions)
		}
	}
}

func TestAnUnseenErrorOnlyRetriesUntilItRepeats(t *testing.T) {
	tk, w, stalls := failureWorld(t, false, "brand_new_error", RepeatN-1)
	w.movePlan, w.performOK = "other", true
	if actions := supervise(tk, "a"); len(*stalls) != 0 || w.did("handoff a login") || has(actions, "login") {
		t.Fatalf("below the repeat count: %v %v %v", *stalls, w.calls, actions)
	}
	tk, w, stalls = failureWorld(t, false, "brand_new_error", RepeatN)
	w.movePlan, w.performOK, w.labels = "other", true, map[string]string{"acct": "Work"}
	actions := supervise(tk, "a")
	if len(*stalls) != 1 || !strings.Contains((*stalls)[0], "4 times on Work") || !w.did("handoff a login") || !has(actions, "a: handoff (login)") {
		t.Fatalf("%v %v %v", *stalls, w.calls, actions)
	}
}

func TestAStallNamesTheErrorAndBothWaysOut(t *testing.T) {
	tk, w, _ := failureWorld(t, false, "account_on_hold", 1)
	w.movePlan, w.labels = "", map[string]string{"acct": "Work"}
	actions := supervise(tk, "a")
	row, _ := db.GetAgentState(tk.Q, "a")
	if !has(actions, "a: STALLED, account_on_hold on Work") || verdict.ParseStuckKind(row.StopKind.String) != verdict.StuckLogin ||
		!strings.HasPrefix(row.Detail.String, "account_on_hold on Work and ") || !strings.Contains(row.Detail.String, "log Work in, or wake it") {
		t.Fatalf("%v %+v", actions, row)
	}
}

// endedWorld is a world whose account "acct" still answers but whose subscription has ended (or not).
func endedWorld(t *testing.T, ended bool) (*Tick, *world) {
	tk, w, stalls := loginWorld(t, false, false)
	tk.Login.Ended = func(string) string {
		if ended {
			return "subscription ended 2026-10-21 (month cycle)"
		}
		return ""
	}
	if len(*stalls) != 0 {
		t.Fatal(*stalls)
	}
	return tk, w
}

// noRooms is each account's no-room row the founder reads.
func noRooms(t *testing.T, tk *Tick) map[string]db.NoRoom {
	t.Helper()
	rows, err := db.NoRooms(tk.Q)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAnAgentLeavesAnAccountWhoseEndHasPassedThoughItStillAnswers(t *testing.T) {
	tk, w := endedWorld(t, true)
	w.movePlan, w.performOK = "other", true
	actions := supervise(tk, "a")
	if !w.did("handoff a ended") || !has(actions, "a: handoff (ended)") || len(noRooms(t, tk)) != 0 {
		t.Fatalf("%v %v %v", w.calls, actions, noRooms(t, tk))
	}
}

func TestBeforeItsEndAnAccountKeepsItsAgents(t *testing.T) {
	tk, w := endedWorld(t, false)
	w.movePlan, w.performOK = "other", true
	if actions := supervise(tk, "a"); w.did("handoff a ended") || has(actions, "handoff") || len(noRooms(t, tk)) != 0 {
		t.Fatalf("%v %v %v", w.calls, actions, noRooms(t, tk))
	}
}

func TestWithNoRoomAnEndedAccountKeepsItsAgentsAndTheFounderIsTold(t *testing.T) {
	tk, w := endedWorld(t, true)
	w.movePlan = ""
	actions := supervise(tk, "a")
	row, _ := db.GetAgentState(tk.Q, "a")
	if w.did("handoff a ended") || has(actions, "STALLED") || row.State == states.Stalled {
		t.Fatalf("an agent on an account that still answers is not stopped for want of another: %v %v %+v", w.calls, actions, row)
	}
	if n := noRooms(t, tk)["acct"]; n.Kind != "ended" || n.Since == 0 {
		t.Fatalf("%+v", noRooms(t, tk))
	}
}

func TestWithNoRoomARefusingAccountStallsItsAgentsAndTheFounderIsTold(t *testing.T) {
	tk, w := endedWorld(t, false)
	tk.Login.Stalled = func(db.Q, string) (string, string, bool) {
		return "a's turn ended on billing_error", "billing_error", true
	}
	w.movePlan = ""
	actions := supervise(tk, "a")
	if n := noRooms(t, tk)["acct"]; !has(actions, "a: STALLED, billing_error on acct") || n.Kind != "login" {
		t.Fatalf("%v %+v", actions, n)
	}
}

func pausedWorld(t *testing.T) (*Tick, *world) {
	tk, w := endedWorld(t, false)
	tk.Login.Paused = func(string) string { return "paused - not picked" }
	return tk, w
}

// An agent leaves a paused account, and once an account that cannot run its model, with no note to the founder.
func TestAnAgentLeavesAPausedAccountOrOneThatCannotRunItsModel(t *testing.T) {
	for kind, world := range map[string]func(*testing.T) (*Tick, *world){"paused": pausedWorld, "credits": refusedWorld} {
		tk, w := world(t)
		w.movePlan, w.performOK = "other", true
		actions := supervise(tk, "a")
		if !w.did("handoff a "+kind) || !has(actions, "a: handoff ("+kind+")") || len(noRooms(t, tk)) != 0 {
			t.Fatalf("%s: %v %v %v", kind, w.calls, actions, noRooms(t, tk))
		}
	}
}

func TestWithNoRoomAPausedAccountKeepsItsAgentsAndTheFounderIsTold(t *testing.T) {
	tk, w := pausedWorld(t)
	w.movePlan = ""
	actions := supervise(tk, "a")
	row, _ := db.GetAgentState(tk.Q, "a")
	if w.did("handoff a paused") || has(actions, "STALLED") || row.State == states.Stalled {
		t.Fatalf("%v %v %+v", w.calls, actions, row)
	}
	if n := noRooms(t, tk)["acct"]; n.Kind != "paused" {
		t.Fatalf("%+v", n)
	}
}

func TestANoRoomRowLeavesOnceTheAccountWorksAgain(t *testing.T) {
	tk, w := endedWorld(t, false)
	stalled := true
	tk.Login.Stalled = func(db.Q, string) (string, string, bool) { return "billing error", "billing_error", stalled }
	w.movePlan = ""
	supervise(tk, "a")
	tk.Q.Exec("UPDATE agent_state SET account = 'acct'")
	if err := tk.noRoomOver(); err != nil || noRooms(t, tk)["acct"].Kind != "login" {
		t.Fatalf("kept while the account is stalled and its agent on it: %v %+v", err, noRooms(t, tk))
	}
	stalled = false // logged in
	if err := tk.noRoomOver(); err != nil || len(noRooms(t, tk)) != 0 {
		t.Fatalf("the account works again: %v %+v", err, noRooms(t, tk))
	}
}

func TestLoginFailureStallsWithoutWritingAnAccountWarning(t *testing.T) {
	const alreadyStalled = false
	tk, world, _ := failureWorld(t, alreadyStalled, "authentication_failed", 1)
	world.movePlan = ""
	actions := supervise(tk, "a")
	row, err := db.GetAgentState(tk.Q, "a")
	if err != nil || row == nil || row.State != states.Stalled || !has(actions, "a: STALLED, login expired on acct") {
		t.Fatalf("login failure = %+v, %v, %v", row, err, actions)
	}
	if warnings := noRooms(t, tk); len(warnings) > 0 {
		t.Fatalf("authentication failure wrote a warning: %+v", warnings)
	}
	tk.Login.Stalled = func(db.Q, string) (string, string, bool) { return "login expired", "authentication_failed", true }
	if err := db.SetNoRoom(tk.Q, "acct", db.NoRoom{Since: tk.Now(), Kind: "login", Room: "no other account"}); err != nil {
		t.Fatal(err)
	}
	if err := tk.noRoomOver(); err != nil || len(noRooms(t, tk)) != 0 {
		t.Fatalf("the legacy authentication warning stayed: %v %+v", err, noRooms(t, tk))
	}
}

func TestANoRoomRowLeavesOnceNoAgentIsOnTheAccount(t *testing.T) {
	tk, w := pausedWorld(t)
	w.movePlan = ""
	supervise(tk, "a")
	tk.Q.Exec("UPDATE agent_state SET account = 'acct'")
	if err := tk.noRoomOver(); err != nil || noRooms(t, tk)["acct"].Kind != "paused" {
		t.Fatalf("kept while the account is paused and its agent on it: %v %+v", err, noRooms(t, tk))
	}
	tk.Q.Exec("INSERT INTO agent_state(agent, state, account, closed_at) VALUES('gone', 'IDLE', 'acct', 500)")
	tk.Q.Exec("UPDATE agent_state SET account = 'other' WHERE agent = 'a'")
	if err := tk.noRoomOver(); err != nil || len(noRooms(t, tk)) != 0 {
		t.Fatalf("its open agents moved; a closed one left on it moves nowhere: %v %+v", err, noRooms(t, tk))
	}
}

func refusedWorld(t *testing.T) (*Tick, *world) {
	tk, w, _ := loginWorld(t, false, false)
	tk.Login.Refused = func(_ db.Q, agent, acct string) string { return "m" }
	return tk, w
}

func TestWithNoAccountThatCanRunItsModelTheAgentIsHeldWithThatReasonNotParked(t *testing.T) {
	tk, w := refusedWorld(t)
	w.movePlan, w.noMove = "", "b: cannot run m without usage credits"
	actions := supervise(tk, "a")
	row, _ := db.GetAgentState(tk.Q, "a")
	if w.did("handoff a credits") || row.State != states.Stalled || !strings.Contains(row.Detail.String, "cannot run m without usage credits on acct") ||
		!has(actions, "a: STALLED, cannot run m without usage credits on acct") || len(noRooms(t, tk)) != 0 {
		t.Fatalf("%v %v %+v %v", w.calls, actions, row, noRooms(t, tk))
	}
	if f := row.StopFactsMap(); f["cause"] != CreditsStall || f["model"] != "m" || f["account"] != "acct" || f["why"] != w.noMove {
		t.Fatalf("the hold keeps no facts for its card: %v", f)
	}
}

func TestARunningTurnIsNotMovedForAnAccountsOldRefusal(t *testing.T) {
	tk, w := refusedWorld(t)
	setState(t, tk, "a", states.Running, 0)
	w.movePlan = "other"
	if supervise(tk, "a"); w.did("handoff a credits") {
		t.Fatalf("%v", w.calls)
	}
}
