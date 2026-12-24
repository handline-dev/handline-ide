package compose

import (
	"database/sql"
	"github.com/handline/handline/go/data/states/statestest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// stallWorld is a database and a home whose account "acct" has a credential written an hour ago.
func stallWorld(t *testing.T) (*sql.DB, team.Accounts, string) {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(teamtest.AccountDir(t, home, "acct"), ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cred := filepath.Join(dir, ".credentials.json")
	os.WriteFile(cred, []byte("c"), 0o600)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(cred, old, old)
	conn, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn, team.Accounts{Home: home}, cred
}

func addEvent(t *testing.T, d *sql.DB, ts int64, agent, kind, payload string) {
	t.Helper()
	if _, err := d.Exec("INSERT INTO events(ts, agent, account, kind, payload) VALUES(?, ?, 'acct', ?, ?)", ts, agent, kind, payload); err != nil {
		t.Fatal(err)
	}
}

func TestAStopOnAStalledAccountLiftsTheStall(t *testing.T) {
	d, accounts, _ := stallWorld(t)
	p := (loginRecovery{accounts: accounts}).ports(nil, nil)
	now := time.Now().Unix()
	if !p.Stall(d, "a", "acct", "oauth_org_not_allowed", "refused", now-10) {
		t.Fatal("not stalled")
	}
	if _, errType, ok := p.Stalled(d, "acct"); !ok || errType != "oauth_org_not_allowed" || accounts.MayStart("acct") {
		t.Fatalf("%v %v: no agent may be placed on a stalled account", errType, ok)
	}
	addEvent(t, d, now, "b", "Stop", `{}`)
	if _, _, ok := p.Stalled(d, "acct"); ok || accounts.Stalled("acct") != nil {
		t.Fatal("a Stop on the account since the stall lifts it")
	}
}

func TestOneCardPerAccountNotPerAgent(t *testing.T) {
	d, accounts, _ := stallWorld(t)
	p := (loginRecovery{accounts: accounts}).ports(nil, nil)
	now := time.Now().Unix()
	if !p.Stall(d, "a", "acct", "oauth_org_not_allowed", "refused", now) || p.Stall(d, "b", "acct", "oauth_org_not_allowed", "refused", now) {
		t.Fatal("the first sighting stands")
	}
	var n int
	d.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'login_expired'").Scan(&n)
	if n != 1 {
		t.Fatalf("%d login_expired events", n)
	}
}

func TestUnliftedFailuresOfOneErrorAreCountedOnTheAccount(t *testing.T) {
	d, accounts, _ := stallWorld(t)
	p := (loginRecovery{accounts: accounts}).ports(nil, nil)
	then := time.Now().Add(-10 * time.Minute).Unix()
	for i, agent := range []string{"a", "b", "a", "b"} {
		addEvent(t, d, then+int64(i), agent, "StopFailure", `{"error": "brand_new_error"}`)
	}
	addEvent(t, d, then+5, "c", "StopFailure", `{"error": "server_error"}`)
	if errType, _, _, _, ok := p.Failed(d, "b", "acct"); !ok || errType != "brand_new_error" || p.Repeats(d, "acct", "brand_new_error") != 4 {
		t.Fatalf("%v %v %d", errType, ok, p.Repeats(d, "acct", "brand_new_error"))
	}
}

func TestALoginSinceTheFailuresLiftsThemAndStopsTheirCount(t *testing.T) {
	d, accounts, cred := stallWorld(t)
	p := (loginRecovery{accounts: accounts}).ports(nil, nil)
	then := time.Now().Add(-10 * time.Minute).Unix()
	for i := int64(0); i < 4; i++ {
		addEvent(t, d, then+i, "a", "StopFailure", `{"error": "brand_new_error"}`)
	}
	os.Chtimes(cred, time.Now(), time.Now()) // a login writes it anew
	if _, _, _, _, ok := p.Failed(d, "a", "acct"); ok || p.Repeats(d, "acct", "brand_new_error") != 0 {
		t.Fatal("a failure before a login says nothing of the account now")
	}
}

func TestRunnerLoginRecoveryUsesAFreshHeartbeatForTheFailedFolder(t *testing.T) {
	board, accounts, _ := stallWorld(t)
	registry := nodes.New(board, accounts.Home)
	registry.AccountFor = func(team.MachineFolder) (string, error) { return "acct", nil }
	for _, stmt := range []sqltext.SQL{
		"INSERT INTO nodes(id, joined_at, working) VALUES('runner', 1, 1)",
		"INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES('a', 'runner', '%1', 1)",
		"INSERT INTO agent_state(agent, account, state, updated) VALUES('a', 'acct', 'IDLE', 1)",
	} {
		if _, err := board.Exec(string(stmt)); err != nil {
			t.Fatal(err)
		}
	}
	logins := loginRecovery{accounts: accounts, nodes: registry}
	ports := logins.ports(nil, nil)
	lift := logins.lift(func(db.Q, string, string) bool { return false }, nil, nil)
	now := time.Now()
	beat := func(wire int, failed bool) {
		registry.Hear("runner", runner.Beat{Wire: wire, Accounts: []runner.BeatAccount{
			{Name: "session-folder", LoginFailed: failed},
			{Name: "other-folder"},
		}}, now)
	}

	const loginFailed, loginGood = true, false
	beat(runner.Wire, loginGood)
	addEvent(t, board, now.Add(-time.Minute).Unix(), "a", "StopFailure", `{"error":"authentication_failed","runner_login_folder":"session-folder","runner_login_node":"runner"}`)
	addEvent(t, board, now.Unix(), "local", "Stop", `{}`)
	kind, _, _, facts, ok := ports.Failed(board, "a", "acct")
	if !ok || kind != "authentication_failed" || facts["login_node"] != "runner" || !accounts.MayStart("acct") {
		t.Fatal("runner login failure should still be pending and leave the local account usable")
	}
	if err := statestest.Stalled(board, "a", string(verdict.StuckLogin), "login expired on runner", facts); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(board, "a")
	if err != nil {
		t.Fatal(err)
	}
	var actions []string
	lift(board, "a", row, &actions)
	if len(actions) != 0 {
		t.Fatal("good heartbeat from before the failure lifted the stall")
	}
	beat(runner.WireLoginRecovery-1, loginGood)
	failureID, err := strconv.ParseInt(facts["failure_event"], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if registry.LoginRecovered("runner", "acct", "", failureID) {
		t.Fatal("a positive heartbeat from an old runner with no failed folder lifted the stall")
	}
	addEvent(t, board, now.Unix(), "a", "UserPromptSubmit", `{}`)
	beat(runner.Wire, loginFailed)
	lift(board, "a", row, &actions)
	if len(actions) != 0 {
		t.Fatal("another folder's good login lifted the stall")
	}
	beat(runner.Wire, loginGood)
	lift(board, "a", row, &actions)
	if len(actions) != 1 {
		t.Fatal("fresh good heartbeat for the failed folder did not lift the stall")
	}
	addEvent(t, board, now.Unix(), "a", "StopFailure", `{"error":"billing_error"}`)
	if kind, _, at, facts, ok := ports.Failed(board, "a", "acct"); !ok || kind != "billing_error" || facts != nil ||
		!ports.Stall(board, "a", "acct", kind, "billing", at) || accounts.MayStart("acct") {
		t.Fatal("a runner billing failure should stall the board account")
	}
}

func TestTheReconcilerReleasesAStalledAgentOnceAStopLiftsTheStall(t *testing.T) {
	d, accounts, _ := stallWorld(t)
	p := (loginRecovery{accounts: accounts}).ports(nil, nil)
	now := time.Now().Unix()
	addEvent(t, d, now-10, "a", "StopFailure", `{"error": "account_on_hold"}`)
	p.Stall(d, "a", "acct", "account_on_hold", "held", now-10)
	if err := statestest.Stalled(d, "a", string(verdict.StuckLogin), "account_on_hold on acct and no other account can take it (none) - hl login acct", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("UPDATE agent_state SET account = 'acct' WHERE agent = 'a'"); err != nil {
		t.Fatal(err)
	}
	lift := (loginRecovery{accounts: accounts}).lift(func(db.Q, string, string) bool { return false }, nil, nil)
	var actions []string
	row, _ := db.GetAgentState(d, "a")
	if lift(d, "a", row, &actions); len(actions) != 0 {
		t.Fatalf("lifted while stalled: %v", actions)
	}
	addEvent(t, d, now, "b", "Stop", `{}`)
	if lift(d, "a", row, &actions); len(actions) != 1 {
		t.Fatalf("%v", actions)
	}
	if row, _ = db.GetAgentState(d, "a"); row.State != states.Idle {
		t.Fatalf("%+v", row)
	}
}

func TestLoginLiftRetriesAnUnsentResumeAndDoesNotPromptOtherAgents(t *testing.T) {
	board, accounts, _ := stallWorld(t)
	now := time.Now().Unix()
	addEvent(t, board, now-10, "failed", "StopFailure", `{"error":"authentication_failed"}`)
	if _, err := accounts.StallAccount("acct", "authentication_failed", "turn failed", time.Unix(now-10, 0)); err != nil {
		t.Fatal(err)
	}
	addEvent(t, board, now, "other", "Stop", `{}`)
	for _, agent := range []string{"failed", "idle"} {
		if err := statestest.Stalled(board, agent, string(verdict.StuckLogin), "login failed", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := board.Exec("UPDATE agent_state SET account = 'acct' WHERE agent = ?", agent); err != nil {
			t.Fatal(err)
		}
	}
	attempts := 0
	lift := (loginRecovery{accounts: accounts}).lift(func(db.Q, string, string) bool { return false }, func(_ db.Q, agent string) bool {
		if agent != "failed" {
			t.Fatalf("prompted %s, which did not fail a turn", agent)
		}
		attempts++
		return attempts > 1
	}, nil)
	try := func(agent, want string) {
		t.Helper()
		row, err := db.GetAgentState(board, agent)
		if err != nil {
			t.Fatal(err)
		}
		var actions []string
		lift(board, agent, row, &actions)
		row, err = db.GetAgentState(board, agent)
		if err != nil || row.State != want {
			t.Fatalf("%s after lift: %+v, want %s (%v)", agent, row, want, err)
		}
	}
	try("idle", states.Idle)
	try("failed", states.Stalled)
	try("failed", states.Idle)
	try("failed", states.Idle)
	if attempts != 2 {
		t.Fatalf("%d prompts, want one refusal and one delivery", attempts)
	}
}

// An agent held because its account cannot run its model stays held until a turn of the model ends well there or another account has
// room for it.
func TestAnAgentHeldOnAModelItsAccountRefusesIsLiftedOnlyWhenItCanGoOn(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	d, accounts, _ := stallWorld(t)
	model := "m1"
	if _, err := team.NewRoster(accounts.Home).Register("t/a", team.RegisterOpts{Model: &model}); err != nil {
		t.Fatal(err)
	}
	hold := func() *db.AgentState {
		t.Helper()
		if err := statestest.Stalled(d, "a", string(verdict.StuckLogin), "cannot run m1 without usage credits on acct", nil); err != nil {
			t.Fatal(err)
		}
		row, _ := db.GetAgentState(d, "a")
		return row
	}
	row := hold()
	d.Exec("UPDATE agent_state SET account = 'acct' WHERE agent = 'a'")
	if err := team.RefuseModelOf(d, accounts.Home, "a", "acct", 100); err != nil {
		t.Fatal(err)
	}
	if got := (loginRecovery{accounts: accounts}).ports(nil, nil).Refused(d, "a", "acct"); got != "m1" {
		t.Fatalf("%q", got)
	}
	room := false
	lift := (loginRecovery{accounts: accounts}).lift(func(db.Q, string, string) bool { return room }, nil, nil)
	var actions []string
	if lift(d, "a", row, &actions); len(actions) != 0 {
		t.Fatalf("lifted while refused with nowhere to go: %v", actions)
	}
	room = true
	if lift(d, "a", row, &actions); len(actions) != 1 {
		t.Fatalf("another account has room: %v", actions)
	}
	row, room, actions = hold(), false, nil
	if err := team.ModelWorked(d, accounts.Home, "a"); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.RefusedBy(d, model); got["acct"] {
		t.Fatalf("a turn that ended well kept it: %v", got)
	}
	if lift(d, "a", row, &actions); len(actions) != 1 {
		t.Fatalf("%v", actions)
	}
}
