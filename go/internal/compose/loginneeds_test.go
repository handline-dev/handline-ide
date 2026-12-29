package compose

import (
	"github.com/handline/handline/go/data/states/statestest"
	"reflect"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/taskboard/supervisor"
)

func TestDeviceLoginNeedsFollowHeldWorkAndPreviewAnEmptyTarget(t *testing.T) {
	p, home, reg := runnerLoginRig(t)
	bob := teamtest.Key(t, home, "bob")
	env := &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}
	t.Cleanup(env.Wait)
	cfg := cfgOf(p)
	env.Ports = p.SupervisorPorts(p.Lifecycle(cfg, LifecycleConfig{Env: env}))
	p.Bind(p.db, env)
	write := func(sql sqltext.SQL, args ...any) {
		t.Helper()
		if _, err := p.db.Exec(string(sql), args...); err != nil {
			t.Fatal(err)
		}
	}
	write("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	write("INSERT INTO nodes(id, joined_at, working) VALUES(?, 1, 1), ('runner', 2, 1)", reg.Self)
	if _, err := (team.Accounts{Home: home, Owner: "p1"}).Add("primary", "claude"); err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, home, "bob", "account", "primary")
	reg.AccountFor = func(team.MachineFolder) (string, error) { return "primary", nil }
	hear := func(accounts ...runner.BeatAccount) {
		reg.Hear("runner", runner.Beat{Version: "test", Wire: runner.Wire, Has: runner.Has{CLIs: []string{"claude"}}, Accounts: accounts}, time.Now())
	}
	hear()
	loginFor := func(agent, person, target string) (*team.LoginNeed, string, error) {
		return p.LoginNeedFor(cfg, agent, person, target)
	}
	need, pin, err := loginFor(bob, "p1", "runner")
	want := &team.LoginNeed{Machine: "runner", Vendor: "claude", Accounts: []string{"primary"}}
	if err != nil || !reflect.DeepEqual(need, want) || pin != "primary" {
		t.Fatalf("move preview before any workspace is there: %+v, pin %q, error %v", need, pin, err)
	}
	write("UPDATE workspaces SET machine = 'runner' WHERE id = (SELECT workspace FROM agents WHERE 'a' || id = ?)", bob)
	rd := &reads.Env{DB: p.db, Home: home, LoginNeedFor: loginFor}
	readRows := func(person, section string) []map[string]any {
		t.Helper()
		out, err := rd.For(person).RequestsNow(nil)
		if err != nil {
			t.Fatal(err)
		}
		return out[section].([]map[string]any)
	}
	if rows := readRows("p1", "turn"); len(rows) != 0 {
		t.Fatalf("an idle agent raised a request: %v", rows)
	}
	write("INSERT INTO board_requests(ts, requester, target, body, kind) VALUES(100, 'p1', ?, 'Review this', 'say')", bob)
	rows := readRows("p1", "turn")
	if len(rows) != 1 || rows[0]["source"] != "login" || !slices.Equal(rows[0]["agents"].([]string), []string{bob}) ||
		!slices.Equal(rows[0]["login_need"].(team.LoginNeed).Accounts, []string{"primary"}) {
		t.Fatalf("held work got %v", rows)
	}
	if rows := readRows("p2", "turn"); len(rows) != 0 {
		t.Fatalf("another person got %v", rows)
	}
	write("INSERT INTO agent_state(agent, state, updated, terminal, account, stop_kind) VALUES(?, 'STALLED', 100, 'pane', 'primary', 'trust')", bob)
	if rows := readRows("p1", "turn"); len(rows) != 0 {
		t.Fatalf("a non-login stall raised a login request: %v", rows)
	}
	write("UPDATE agent_state SET stop_kind = ? WHERE agent = ?", string(verdict.StuckLogin), bob)
	beatAccount := runner.BeatAccount{Name: "primary", Email: "alpha@example.com", Dir: "accounts/primary/.claude"}
	hear(beatAccount)
	if err := db.SetNoRoom(p.db, "primary", db.NoRoom{Since: 100, Kind: "login", Room: "no other account"}); err != nil {
		t.Fatal(err)
	}

	if rows, warnings := readRows("p1", "turn"), readRows("p1", "alerts"); len(rows) != 0 || len(warnings) != 0 {
		t.Fatalf("a stale positive heartbeat raised a login request: rows %v, alerts %v", rows, warnings)
	}
	if warnings := readRows("p2", "alerts"); len(warnings) != 0 {
		t.Fatalf("another person saw the fallback warning: %v", warnings)
	}
	write("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'runner', 'pane', 1)", bob)
	failureID, err := db.AddEventFor(p.db, bob, "primary", "StopFailure",
		db.KV{K: "error", V: "authentication_failed"}, db.KV{K: "runner_login_node", V: "runner"}, db.KV{K: "runner_login_folder", V: "primary"})
	if err != nil {
		t.Fatal(err)
	}
	if err := statestest.Stalled(p.db, bob, string(verdict.StuckLogin), "login failed", map[string]string{
		"login_node": "runner", "login_folder": "primary", "failure_event": strconv.FormatInt(failureID, 10),
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.ClearNoRoom(p.db, "primary"); err != nil {
		t.Fatal(err)
	}
	reg.Hear("runner", runner.Beat{Version: "old", Wire: runner.WireLoginRecovery - 1, MinWire: runner.MinWire,
		Has: runner.Has{CLIs: []string{"claude"}}, Accounts: []runner.BeatAccount{beatAccount}}, time.Now())
	if rows := readRows("p1", "turn"); len(rows) != 0 {
		t.Fatalf("an old runner raised a login request: %v", rows)
	}
	beatAccount.LoginFailed = true
	hear(beatAccount)
	write("DELETE FROM board_requests WHERE target = ?", bob)
	row, err := db.GetAgentState(p.db, bob)
	if err != nil {
		t.Fatal(err)
	}
	if _, need := p.loginStatus(cfg, p.LC.Launch, bob, row); need == nil || !slices.Equal(need.Accounts, []string{"primary"}) {
		t.Fatalf("the failed terminal's agent view got %+v", need)
	}
	if rows := readRows("p1", "turn"); len(rows) != 1 || !slices.Equal(rows[0]["login_need"].(team.LoginNeed).Accounts, []string{"primary"}) {
		t.Fatalf("the failed terminal raised %v", rows)
	}
	if warnings := readRows("p1", "alerts"); len(warnings) != 0 {
		t.Fatalf("the actionable row duplicated a warning: %v", warnings)
	}
	otherFolder := runner.BeatAccount{Name: "second", Email: beatAccount.Email, Dir: "accounts/second/.claude"}
	hear(beatAccount, otherFolder)
	if rows := readRows("p1", "turn"); len(rows) != 1 {
		t.Fatalf("a healthy second folder hid the failed folder: %v", rows)
	}
	beatAccount.LoginFailed = false
	otherFolder.LoginFailed = true
	hear(beatAccount, otherFolder)
	if rows, warnings := readRows("p1", "turn"), readRows("p1", "alerts"); len(rows) != 0 || len(warnings) != 0 {
		t.Fatalf("the login landed, but the row stayed: rows %v, alerts %v", rows, warnings)
	}
}

func TestALocalFailedPromptNeedsLoginEvenWithNoPendingDelivery(t *testing.T) {
	p, home := rig(t)
	cfg := cfgOf(p)
	env := &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}
	t.Cleanup(env.Wait)
	env.Ports = p.SupervisorPorts(p.Lifecycle(cfg, LifecycleConfig{Env: env}))
	p.Bind(p.db, env)
	accounts := team.Accounts{Home: home, Owner: "p1"}
	if _, err := accounts.Add("primary", "claude"); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if _, err := accounts.StallAccount("primary", "authentication_failed", "turn failed", now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"alice", "bob"} {
		teamtest.Set(t, home, name, "account", "primary")
		agent := teamtest.Key(t, home, name)
		if _, err := p.db.Exec("INSERT INTO agent_state(agent, state, updated, terminal, account, stop_kind) VALUES(?, 'STALLED', ?, ?, 'primary', ?)",
			agent, now.Unix(), name+"-pane", string(verdict.StuckLogin)); err != nil {
			t.Fatal(err)
		}
	}
	bob := teamtest.Key(t, home, "bob")
	if _, err := db.AddEventFor(p.db, bob, "primary", "StopFailure", db.KV{K: "error", V: "authentication_failed"}); err != nil {
		t.Fatal(err)
	}
	rd := (&reads.Env{DB: p.db, Home: home, LoginNeedFor: func(agent, person, target string) (*team.LoginNeed, string, error) {
		return p.LoginNeedFor(cfg, agent, person, target)
	}}).For("p1")
	out, err := rd.RequestsNow(nil)
	if err != nil {
		t.Fatal(err)
	}
	rows := out["turn"].([]map[string]any)
	if len(rows) != 1 || !slices.Equal(rows[0]["agents"].([]string), []string{bob}) {
		t.Fatalf("only the agent whose own prompt failed should wait for login: %v", rows)
	}
	accounts.ClearStall("primary")
	out, err = rd.RequestsNow(nil)
	if err != nil {
		t.Fatal(err)
	}
	if rows := out["turn"].([]map[string]any); len(rows) != 0 {
		t.Fatalf("the recovered login still raised a request: %v", rows)
	}
}
