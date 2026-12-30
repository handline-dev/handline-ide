package adminwrites

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

func TestAccountLogoutLogsOutOneMachineAndLeavesTheOther(t *testing.T) {
	r := newRig(t)
	r.loggedIn("main")
	if _, err := joined.NodeID(r.home, nil); err != nil {
		t.Fatal(err)
	}
	credential := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", ".credentials.json")
	var ran []string
	r.e.Run = func(argv []string, env map[string]string) int {
		ran = append(ran, strings.Join(argv, " "))
		os.Remove(credential)
		return 0
	}
	var runners []string
	var localLogouts []string
	r.e.LocalLoggedOut = func(account string) { localLogouts = append(localLogouts, account) }
	r.e.LogOutOn = func(node, acct string) error {
		if node == "n-off" {
			return &weblogin.Refusal{Reason: "n-off is offline"}
		}
		runners = append(runners, node+"/"+acct)
		return nil
	}

	if res := r.result(r.one("account.logout", `{"account":"main","machine":"n-studio","request_id":"lo1"}`)); res["accepted"] != true {
		t.Fatalf("%v", res)
	}
	if !slices.Equal(runners, []string{"n-studio/main"}) || len(ran) != 0 {
		t.Fatalf("runners %v, here %v", runners, ran)
	}
	if _, err := os.Stat(credential); err != nil {
		t.Fatal("a runner's logout logged this machine out")
	}
	if m := r.one("account.logout", `{"account":"main","machine":"n-off","request_id":"lo2"}`); r.code(m) != "refused" || !strings.Contains(r.reason(m), "offline") {
		t.Fatalf("%v", m)
	}

	self := joined.NodeIDOf(r.home)
	res := r.result(r.one("account.logout", `{"account":"main","machine":"`+self+`","request_id":"lo3"}`))
	if res["accepted"] != true || !slices.Equal(ran, []string{"claude auth logout"}) || len(runners) != 1 {
		t.Fatalf("%v, here %v, runners %v", res, ran, runners)
	}
	if !slices.Contains(paths.ListAccounts(r.home), "main") {
		t.Fatal("the account went with its login")
	}
	if m := r.one("account.logout", `{"account":"main","request_id":"lo4"}`); r.code(m) != "refused" || !strings.Contains(r.reason(m), "not logged in on ") {
		t.Fatalf("logged out again: %v", m)
	}
	if !slices.Equal(localLogouts, []string{"main"}) {
		t.Fatalf("local logout observations: %v", localLogouts)
	}
}

func TestAccountLogoutIsRefusedWhileAnAgentOfItRunsOnThatMachine(t *testing.T) {
	r := newRig(t)
	r.loggedIn("main")
	r.e.Run = func([]string, map[string]string) int { t.Fatal("logged out under a running agent"); return 0 }
	r.e.LogOutOn = func(string, string) error { t.Fatal("logged out under a running agent"); return nil }
	alice, bob := teamtest.Key(t, r.home, "alice"), teamtest.Key(t, r.home, "bob")
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO nodes(id, person, joined_at) VALUES('n-studio', 1, 0)"),
		storetest.Q("INSERT INTO agent_state(agent, state, updated, account) VALUES(?, 'idle', 1, 'main'), (?, 'idle', 1, 'main')", alice, bob),
		storetest.Q("INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, 'n-studio', 'h', 1)", bob)} {
		if _, err := r.e.DB.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	for machine, agent := range map[string]string{"": alice, "n-studio": bob} {
		params := `{"account":"main","request_id":"r` + machine + `"}`
		if machine != "" {
			params = `{"account":"main","machine":"` + machine + `","request_id":"r` + machine + `"}`
		}
		m := r.one("account.logout", params)
		if r.code(m) != "refused" || !strings.Contains(r.reason(m), "session open there for <@"+agent+">") || strings.Contains(r.reason(m), ", ") {
			t.Fatalf("on %q: %v", machine, m)
		}
	}
}

func TestAccountLogoutStopsTheAgentsFirstAndReleasesAfter(t *testing.T) {
	r := newRig(t)
	var order []string
	r.e.StopForLogout = func(node, acct string) (func(), error) {
		order = append(order, "stop "+node+"/"+acct)
		return func() { order = append(order, "release") }, nil
	}
	r.e.CanLogOutOn = func(string, string) error { return &weblogin.Refusal{Reason: "n-off is offline"} }
	credential := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", ".credentials.json")
	r.e.Run = func([]string, map[string]string) int {
		order = append(order, "logout")
		os.Remove(credential)
		return 0
	}
	r.e.LogOutOn = func(string, string) error { return nil }
	// A logout that would be refused ends no session.
	for params, want := range map[string]string{
		`{"account":"main","stop_agents":true,"request_id":"s-here"}`:                    "not logged in on ",
		`{"account":"main","machine":"n-off","stop_agents":true,"request_id":"s-there"}`: "offline",
	} {
		if m := r.one("account.logout", params); r.code(m) != "refused" || !strings.Contains(r.reason(m), want) || len(order) != 0 {
			t.Fatalf("%s: %v, %v", params, m, order)
		}
	}
	r.loggedIn("main")
	if res := r.result(r.one("account.logout", `{"account":"main","stop_agents":true,"request_id":"s-go"}`)); res["accepted"] != true {
		t.Fatalf("%v", res)
	}
	if !slices.Equal(order, []string{"stop /main", "logout", "release"}) {
		t.Fatalf("order %v", order)
	}
}
