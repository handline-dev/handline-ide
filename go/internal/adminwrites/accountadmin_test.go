package adminwrites

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestAccountAddMakesAndLinksTheDirectoryAndLogsNothingIn(t *testing.T) {
	r := newRig(t)
	shared := filepath.Join(r.home, "shared", ".claude")
	os.MkdirAll(filepath.Join(shared, "skills"), 0o755)
	os.WriteFile(filepath.Join(shared, "settings.json"), []byte("{}"), 0o644)
	var told []string
	r.e.Changed = func(a string) { told = append(told, a) }
	call := `{"account":"spare","request_id":"ad1"}`
	res := r.result(r.one("account.add", call))
	if res["account"] != "spare" || res["accepted"] != true {
		t.Fatalf("%v", res)
	}
	cdir := filepath.Join(teamtest.AccountDir(t, r.home, "spare"), ".claude")
	for item, want := range map[string]string{"settings.json": filepath.Join(shared, "settings.json"), "skills": filepath.Join(shared, "skills")} {
		if got, err := os.Readlink(filepath.Join(cdir, item)); err != nil || got != want {
			t.Errorf("%s -> %q (%v), want %q", item, got, err, want)
		}
	}
	if _, err := os.Stat(filepath.Join(cdir, ".credentials.json")); err == nil {
		t.Fatal("an account that was only added is logged in")
	}
	if len(told) != 1 || told[0] != "spare" {
		t.Fatalf("the accounts topic was told %v", told)
	}
	if again := r.result(r.one("account.add", call)); again["replayed"] != true || len(told) != 1 {
		t.Fatalf("a retry answers what the first did: %v", again)
	}
	// another vendor records itself; one with no driver is refused and leaves nothing
	r.result(r.one("account.add", `{"account":"oc","vendor":"opencode","request_id":"ad2"}`))
	if b, _ := os.ReadFile(filepath.Join(paths.AccountDir(r.home, "oc"), "vendor")); string(b) != "opencode\n" {
		t.Fatalf("vendor file %q", b)
	}
	m := r.one("account.add", `{"account":"x","vendor":"nope","request_id":"ad3"}`)
	if r.code(m) != "bad_request" || m["error"].(map[string]any)["data"].(map[string]any)["field"] != "vendor" {
		t.Fatalf("%v", m)
	}
	if paths.AccountKey(r.home, "x") != "" || slices.Contains(paths.ListAccounts(r.home), "x") {
		t.Fatal("a refusal left an account behind")
	}
}

func TestAccountAddRefusesABadNameAndANameInUse(t *testing.T) {
	r := newRig(t)
	for i, name := range []string{"", "a/b", ".hidden", "yes: no"} {
		m := r.one("account.add", fmt.Sprintf(`{"account":%q,"request_id":"bn%d"}`, name, i))
		if r.code(m) != "bad_request" || m["error"].(map[string]any)["data"].(map[string]any)["field"] != "account" {
			t.Errorf("%q: %v", name, m)
		}
	}
	m := r.one("account.add", `{"account":"main","request_id":"bn9"}`)
	if r.code(m) != "refused" || m["error"].(map[string]any)["data"].(map[string]any)["gate"] != "state" {
		t.Fatalf("a name in use: %v", m)
	}
}

// An account.add with no name names the account account<n>, n one past the accounts there are, and moves on past a name in use.
func TestAccountAddWithNoNameNamesItAfterTheCount(t *testing.T) {
	r := newRig(t)
	have := len(paths.ListAccounts(r.home))
	next := fmt.Sprintf("account%d", have+1)
	if res := r.result(r.one("account.add", `{"request_id":"an1"}`)); res["account"] != next {
		t.Fatalf("%v, want %s", res, next)
	}
	r.result(r.one("account.add", fmt.Sprintf(`{"account":"account%d","request_id":"an2"}`, have+3)))
	if res := r.result(r.one("account.add", `{"request_id":"an3"}`)); res["account"] != fmt.Sprintf("account%d", have+4) {
		t.Fatalf("past the one in use: %v", res)
	}
	if res := r.result(r.one("account.add", `{"request_id":"an1"}`)); res["replayed"] != true || res["account"] != next {
		t.Fatalf("a retry answers the name it gave: %v", res)
	}
	if m := r.one("account.add", `{"account":5,"request_id":"an4"}`); r.code(m) != "bad_request" {
		t.Fatalf("a name that is no string: %v", m)
	}
}

func (r *rig) loggedIn(acct string) {
	cdir := filepath.Join(teamtest.AccountDir(r.t, r.home, acct), ".claude")
	os.MkdirAll(cdir, 0o755)
	os.WriteFile(filepath.Join(cdir, ".credentials.json"), []byte("{}"), 0o600)
}

func TestAccountRemoveDryRunChangesAndRecordsNothing(t *testing.T) {
	r := newRig(t)
	r.loggedIn("main")
	res := r.result(r.one("account.remove", `{"account":"main","dry_run":true,"request_id":"dr1"}`))
	plan, _ := res["plan"].([]any)
	if res["would_remove"] != true || len(plan) < 5 || !strings.Contains(plan[1].(string), "claude auth logout") {
		t.Fatalf("%v", res)
	}
	if _, err := os.Stat(teamtest.AccountDir(t, r.home, "main")); err != nil {
		t.Fatal("a dry run moved the account")
	}
	var events, replies int
	r.e.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'rpc_write'").Scan(&events)
	r.e.DB.QueryRow("SELECT COUNT(*) FROM rpc_replies").Scan(&replies)
	if events != 0 || replies != 0 {
		t.Fatalf("a dry run recorded %d events and %d replies", events, replies)
	}
}

func TestAccountRemoveLogsOutDeletesTheFolderAndForgetsItOnTheAgents(t *testing.T) {
	r := newRig(t)
	r.loggedIn("main")
	for _, q := range []sqltext.SQL{
		"INSERT INTO agent_state(agent, state, updated, account, account_source, resume_session, closed_at) VALUES('alice', 'idle', 1, 'main', 'x', 'sess', 5)",
		"INSERT INTO cursors(name, row_id, updated) VALUES('usage-poll:main', 3, 0)"} {
		if _, err := r.e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	var ran []string
	r.e.Run = func(argv []string, env map[string]string) int {
		ran = append(ran, strings.Join(argv, " "))
		os.Remove(filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", ".credentials.json")) // claude removes its own credential
		return 0
	}
	if m := r.one("account.remove", `{"account":"main","request_id":"rm0"}`); r.code(m) != "bad_request" {
		t.Fatalf("without the confirmation: %v", m)
	}
	if m := r.one("account.remove", `{"account":"main","confirm":"other","request_id":"rm0"}`); r.code(m) != "bad_request" {
		t.Fatalf("with another name: %v", m)
	}
	dir := teamtest.AccountDir(t, r.home, "main")
	res := r.result(r.one("account.remove", `{"account":"main","confirm":"main","request_id":"rm1"}`))
	if len(ran) != 1 || ran[0] != "claude auth logout" || res["accepted"] != true || !strings.HasPrefix(res["said"].(string), "removed account 'main' (logged out, folder deleted)") {
		t.Fatalf("%v %v", ran, res)
	}
	if paths.AccountKey(r.home, "main") != "" || slices.Contains(paths.ListAccounts(r.home), "main") {
		t.Fatal("the account is still on the roster")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
	var account, resume any
	r.e.DB.QueryRow("SELECT account, resume_session FROM agent_state WHERE agent = 'alice'").Scan(&account, &resume)
	var polls int
	r.e.DB.QueryRow("SELECT COUNT(*) FROM cursors WHERE name = 'usage-poll:main'").Scan(&polls)
	if account != nil || resume != nil || polls != 0 {
		t.Fatalf("account %v resume %v polls %d", account, resume, polls)
	}
	if m := r.one("account.remove", `{"account":"main","confirm":"main","request_id":"rm2"}`); !isSettled(r, m, "removed", askedEnd) {
		t.Fatalf("a retry after the removal: %v", m)
	}
}

func TestAccountRemoveIsRefusedWhileAnAgentIsOnItAndWhenTheLogoutFails(t *testing.T) {
	r := newRig(t)
	r.loggedIn("main")
	r.e.Run = func([]string, map[string]string) int { return 1 }
	rm := func(rid string) map[string]any {
		return r.one("account.remove", fmt.Sprintf(`{"account":"main","confirm":"main","request_id":%q}`, rid))
	}
	refusal := func(m map[string]any) string {
		t.Helper()
		if r.code(m) != "refused" || m["error"].(map[string]any)["data"].(map[string]any)["gate"] != "state" {
			t.Fatalf("not a state refusal: %v", m)
		}
		return m["error"].(map[string]any)["message"].(string)
	}
	alice := teamtest.Key(t, r.home, "alice")
	if _, err := r.e.DB.Exec("INSERT INTO agent_state(agent, state, updated, account) VALUES(?, 'idle', 1, 'main')", alice); err != nil {
		t.Fatal(err)
	}
	if got := refusal(rm("g2")); !strings.Contains(got, "has a session open for <@"+alice+">") {
		t.Fatalf("%q", got)
	}
	r.e.DB.Exec("UPDATE agent_state SET closed_at = ? WHERE agent = ?", time.Now().Unix(), alice)
	if got := refusal(rm("g3")); !strings.Contains(got, "logout failed - 'main' is still logged in, so it stays") {
		t.Fatalf("%q", got)
	}
	if _, err := os.Stat(filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude", ".credentials.json")); err != nil {
		t.Fatal("a refused removal touched the account")
	}
	if _, err := os.Stat(filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".removing")); err == nil {
		t.Fatal("the removal marker was left behind")
	}
}

// A person's second account asks how their agents are placed, on each of their rows, until they answer: Skip (manual) asks no more, and
// another person's answer is not theirs.
func TestASecondAccountAsksPlacementOnceUntilItIsAnswered(t *testing.T) {
	r := newRig(t)
	for _, q := range []sqltext.SQL{"DELETE FROM accounts", "UPDATE people SET account_split = NULL"} { // an owner with no account and no choice yet
		if _, err := r.e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	ask := func(rid, name string) any {
		return r.result(r.one("account.add", fmt.Sprintf(`{"account":%q,"request_id":%q}`, name, rid)))["placement_ask"]
	}
	if got := ask("pa1", "first"); got != false {
		t.Fatalf("a first account asks: %v", got)
	}
	var told []string
	r.e.Changed = func(a string) { told = append(told, a) }
	if got := ask("pa2", "second"); got != true || fmt.Sprint(told) != "[second first]" {
		t.Fatalf("a second account does not ask, or its first's row is not told: %v %v", got, told)
	}
	var owner string
	if err := r.e.DB.QueryRow("SELECT owner FROM accounts WHERE name = 'second'").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at, account_split) VALUES(9, 'Mina', 'member', 0, 'auto')"); err != nil {
		t.Fatal(err)
	}
	if got := ask("pa3", "third"); got != true {
		t.Fatalf("another person's answer answered it: %v", got)
	}
	if err := team.SetAccountSplit(r.e.DB, owner, config.SplitManual); err != nil {
		t.Fatal(err)
	}
	if got := ask("pa4", "fourth"); got != false {
		t.Fatalf("a Skip asks again: %v", got)
	}
}
