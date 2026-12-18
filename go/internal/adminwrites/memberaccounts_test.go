package adminwrites

import (
	"errors"
	"fmt"
	"slices"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// refusalGate is the gate err refuses at, "" for no refusal.
func refusalGate(err error) string {
	var no *rpc.Error
	if errors.As(err, &no) {
		gate, _ := no.Data["gate"].(string)
		return gate
	}
	return ""
}

// remoteLogins starts every login on another machine as waiting, as a runner does.
type remoteLogins struct{ started []string }

func (f *remoteLogins) Start(node, account, _ string) (weblogin.Login, error) {
	f.started = append(f.started, node+" "+account)
	return weblogin.Login{ID: "r" + node, State: weblogin.Waiting, URL: "https://claude.example/x"}, nil
}
func (f *remoteLogins) Code(string, string, string) error { return nil }
func (f *remoteLogins) Cancel(string, string) error       { return nil }
func (f *remoteLogins) State(_, id string) (weblogin.Login, error) {
	return weblogin.Login{ID: id, State: weblogin.Waiting}, nil
}

// A member adds an account of their own, which is kept for them, and logs it in where their seats run: the master, the owner's machine
// a workspace runs on, a machine of their own. A machine that is none of those, or the owner's account or login, is refused. The
// handlers run outside a served call here, so a reply's record fails after the work it answers: the account row and the login are
// what count.
func TestAMemberLogsInTheirOwnAccountWhereTheirSeatsRun(t *testing.T) {
	r := loginRig(t)
	remote := &remoteLogins{}
	r.e.Logins.Self, r.e.Logins.Remote = "n-master", remote
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0);
		INSERT INTO nodes(id, person, joined_at) VALUES('n-master', 1, 0), ('n-studio', 1, 0), ('n-spare', 1, 0), ('n-kim', 2, 0);
		INSERT INTO workspaces(name, folder, created_at, machine) VALUES('studio', '/w', 0, 'n-studio')`); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := r.e.accountAdd(kim, map[string]any{"account": "kims", "request_id": "a1"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused an account: %v", err)
	}
	var owner string
	if err := r.e.DB.QueryRow("SELECT owner FROM accounts WHERE name = 'kims'").Scan(&owner); err != nil || owner != "p2" {
		t.Fatalf("Kim's new account is kept for %q (%v)", owner, err)
	}
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "machine": "n-spare", "request_id": "l0"}); refusalGate(err) != "role" {
		t.Fatalf("Kim logged in on a machine of the owner's no workspace runs on: %v", err)
	}
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "main", "request_id": "l1"}); refusalGate(err) != "role" {
		t.Fatalf("Kim logged in the owner's account: %v", err)
	}
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "request_id": "l2"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused a login on the master: %v", err)
	}
	if l := r.e.Logins.Of("kims"); l == nil || l.State != "waiting" {
		t.Fatalf("Kim's login on the master: %+v", l)
	}
	if err := r.e.Logins.Cancel(r.e.Logins.Of("kims").ID); err != nil {
		t.Fatal(err)
	}
	for i, node := range []string{"n-studio", "n-kim"} {
		if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "machine": node, "request_id": fmt.Sprint("m", i)}); refusalGate(err) != "" {
			t.Fatalf("Kim was refused a login on %s: %v", node, err)
		}
		if err := r.e.Logins.Cancel(r.e.Logins.Of("kims").ID); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"n-studio kims", "n-kim kims"}; !slices.Equal(remote.started, want) {
		t.Fatalf("logins started elsewhere: %v", remote.started)
	}
	owners := r.result(r.one("account.login", `{"account":"main","request_id":"l4"}`))
	id, _ := owners["login_id"].(string)
	if _, err := r.e.accountLoginCode(kim, map[string]any{"login_id": id, "code": "x"}); refusalGate(err) != "role" {
		t.Fatalf("Kim sent a code to the owner's login: %v", err)
	}
	if _, err := r.e.accountLoginCancel(kim, map[string]any{"login_id": id, "request_id": "c1"}); refusalGate(err) != "role" {
		t.Fatalf("Kim cancelled the owner's login: %v", err)
	}
}

// An owner's account is kept for that owner, whoever of the owners adds it.
func TestAnAccountIsKeptForTheOwnerWhoAddsIt(t *testing.T) {
	r := loginRig(t)
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'owner', 0)`); err != nil {
		t.Fatal(err)
	}
	lee := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "device", Key: "p3", Person: "p3"}}
	if _, err := r.e.accountAdd(lee, map[string]any{"account": "lees", "request_id": "a1"}); refusalGate(err) != "" {
		t.Fatalf("Lee was refused an account: %v", err)
	}
	var owner string
	if err := r.e.DB.QueryRow("SELECT owner FROM accounts WHERE name = 'lees'").Scan(&owner); err != nil || owner != "p3" {
		t.Fatalf("Lee's new account is kept for %q (%v)", owner, err)
	}
}

// Removing a person logs each account kept for them out of the other machines, then out of this one with the vendor's own logout,
// and removes it, sessions of theirs still on it or not; another person's account is left. One another machine did not log out
// stays, still theirs.
func TestARemovedPersonsAccountsAreLoggedOutEverywhere(t *testing.T) {
	r := loginRig(t)
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Kim', 'member', 0, 1)`); err != nil {
		t.Fatal(err)
	}
	for _, acct := range []string{"kims", "kims-work"} {
		if _, err := (team.Accounts{Home: r.home, Owner: "p2"}).Add(acct, "claude"); err != nil {
			t.Fatal(err)
		}
	}
	r.loggedIn("kims")
	alice := paths.AgentKey(r.home, "alice")
	if _, err := r.e.DB.Exec("INSERT INTO agent_state(agent, state, updated, account) VALUES(?, 'working', 1, 'kims')", alice); err != nil {
		t.Fatal(err)
	}
	if users, err := (team.Accounts{Home: r.home}).UsersOf(r.e.DB, "kims"); err != nil || len(users) != 1 {
		t.Fatalf("a session is open on kims: %v (%v)", users, err)
	}
	kimsDir := teamtest.AccountDir(t, r.home, "kims")
	var elsewhere, here []string
	r.e.LogOutElsewhere = func(acct string) error {
		elsewhere = append(elsewhere, acct)
		if acct == "kims-work" {
			return errors.New("box is offline")
		}
		return nil
	}
	r.e.Run = func(argv []string, env map[string]string) int {
		here = append(here, strings.Join(argv, " ")+" "+env["CLAUDE_CONFIG_DIR"])
		os.Remove(filepath.Join(env["CLAUDE_CONFIG_DIR"], ".credentials.json")) // claude removes its own credential
		return 0
	}
	err := r.e.LogOutAccountsOf("p2")
	if err == nil || !strings.Contains(err.Error(), "box is offline") {
		t.Fatalf("an account another machine did not log out is not told: %v", err)
	}
	if !slices.Equal(elsewhere, []string{"kims", "kims-work"}) {
		t.Fatalf("logged out elsewhere: %v", elsewhere)
	}
	left, err := team.AccountsOf(r.e.DB, "p2")
	if err != nil || len(left) != 1 || !left["kims-work"] {
		t.Fatalf("Kim's accounts left: %v (%v)", left, err)
	}
	if _, err := os.Stat(kimsDir); !os.IsNotExist(err) {
		t.Fatalf("kims's folder is still here: %v", err)
	}
	if slices.Contains(paths.ListAccounts(r.home), "kims") || !slices.Contains(paths.ListAccounts(r.home), "main") {
		t.Fatalf("accounts here: %v", paths.ListAccounts(r.home))
	}
	if want := "claude auth logout " + kimsDir; len(here) != 1 || !strings.HasPrefix(here[0], want) {
		t.Fatalf("logged out here: %v", here)
	}
}

// A member removes an account kept for them, and is refused the owner's. The handler runs outside a served call, so it is given no
// request_id to record.
func TestAMemberRemovesTheirOwnAccountOnly(t *testing.T) {
	r := loginRig(t)
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := (team.Accounts{Home: r.home, Owner: "p2"}).Add("kims", "claude"); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := r.e.accountRemove(kim, map[string]any{"account": "main", "confirm": "main"}); refusalGate(err) != "role" {
		t.Fatalf("Kim removed the owner's account: %v", err)
	}
	if _, err := r.e.accountRemove(kim, map[string]any{"account": "kims", "confirm": "kims"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused their own account: %v", err)
	}
	if left := paths.ListAccounts(r.home); slices.Contains(left, "kims") || !slices.Contains(left, "main") {
		t.Fatalf("accounts left: %v", left)
	}
}

// Cancelling the first login of an account just added removes the account; one logged in by the time of the cancel, or before, stays.
func TestACancelledAddLeavesNoAccount(t *testing.T) {
	r := loginRig(t)
	r.result(r.one("account.add", `{"account":"fresh","request_id":"a1"}`))
	cancel := func(acct, rid string) map[string]any {
		t.Helper()
		id, _ := r.result(r.one("account.login", fmt.Sprintf(`{"account":%q,"request_id":"l%s"}`, acct, rid)))["login_id"].(string)
		return r.result(r.one("account.login_cancel", fmt.Sprintf(`{"login_id":%q,"request_id":"c%s"}`, id, rid)))
	}
	if res := cancel("fresh", "1"); res["account_removed"] != "fresh" {
		t.Fatalf("the cancelled Add's reply: %v", res)
	}
	if slices.Contains(paths.ListAccounts(r.home), "fresh") {
		t.Fatal("a cancelled Add left its account")
	}
	r.result(r.one("account.add", `{"account":"coded","request_id":"a2"}`))
	id, _ := r.result(r.one("account.login", `{"account":"coded","request_id":"l3"}`))["login_id"].(string)
	r.loggedIn("coded") // the code was sent and claude wrote its credential just before the cancel
	if res := r.result(r.one("account.login_cancel", fmt.Sprintf(`{"login_id":%q,"request_id":"c3"}`, id))); res["account_removed"] != nil {
		t.Fatalf("a cancel removed an account logged in meanwhile: %v", res)
	}
	r.loggedIn("main")
	if res := cancel("main", "2"); res["account_removed"] != nil {
		t.Fatalf("a cancelled login of an account in use: %v", res)
	}
	if !slices.Contains(paths.ListAccounts(r.home), "main") {
		t.Fatal("a cancelled login removed an account in use")
	}
}
