package adminwrites

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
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

// A member adds an account of their own, which is kept for them, and logs it in where their work may start: the master, a machine
// shared with them, a machine of their own. A machine that is none of those (the owner's, unshared though a workspace runs on it, or
// its Share not yet approved), or the owner's account or login, is refused. The
// handlers run outside a served call here, so a reply's record fails after the work it answers: the account row and the login are
// what count.
func TestAMemberLogsInTheirOwnAccountWhereTheirWorkMayStart(t *testing.T) {
	r := loginRig(t)
	remote := &remoteLogins{}
	r.e.Logins.Self, r.e.Logins.Remote = "n-master", remote
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0);
		INSERT INTO nodes(id, person, joined_at, share) VALUES('n-master', 1, 0, NULL), ('n-studio', 1, 0, NULL), ('n-lent', 1, 0, 'team'),
			('n-asked', 1, 0, 'team'), ('n-kim', 2, 0, NULL);
		INSERT INTO workspaces(name, folder, created_at, machine) VALUES('studio', '/w', 0, 'n-studio')`); err != nil {
		t.Fatal(err)
	}
	for node, state := range map[string]string{"n-lent": owners.ShareApproved, "n-asked": owners.ShareWaiting} {
		if _, err := owners.KeepShare(protected.New(r.e.Home), node, owners.ShareRecord{Person: "p1", State: state, By: "p1", At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := r.e.accountAdd(kim, map[string]any{"account": "kims", "request_id": "a1"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused an account: %v", err)
	}
	var owner string
	if err := r.e.DB.QueryRow("SELECT owner FROM accounts WHERE name = 'kims'").Scan(&owner); err != nil || owner != "p2" {
		t.Fatalf("Kim's new account is kept for %q (%v)", owner, err)
	}
	for i, node := range []string{"n-studio", "n-asked"} {
		if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "machine": node, "request_id": fmt.Sprint("n", i)}); refusalGate(err) != "role" {
			t.Fatalf("Kim logged in on %s, not shared with her: %v", node, err)
		}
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
	for i, node := range []string{"n-lent", "n-kim"} {
		if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "machine": node, "request_id": fmt.Sprint("m", i)}); refusalGate(err) != "" {
			t.Fatalf("Kim was refused a login on %s: %v", node, err)
		}
		if err := r.e.Logins.Cancel(r.e.Logins.Of("kims").ID); err != nil {
			t.Fatal(err)
		}
	}
	if want := []string{"n-lent kims", "n-kim kims"}; !slices.Equal(remote.started, want) {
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
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at, removed_at, join_state) VALUES(2, 'Kim', 'member', 0, 1, 'removing')`); err != nil {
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

// A member removes an account kept for them and is refused the owner's; a dry run of the owner's is refused too. The call has no
// request_id, as one outside a served call cannot record its write.
func TestAMemberRemovesOnlyTheirOwnAccount(t *testing.T) {
	r := loginRig(t)
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)`); err != nil {
		t.Fatal(err)
	}
	if _, err := (team.Accounts{Home: r.home, Owner: "p2"}).Add("kims", "claude"); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	for _, p := range []map[string]any{{"account": "main", "dry_run": true}, {"account": "main", "confirm": "main", "request_id": "r1"}} {
		if _, err := r.e.accountRemove(kim, p); refusalGate(err) != "role" {
			t.Fatalf("Kim removed the owner's account (%v): %v", p, err)
		}
	}
	if _, err := r.e.accountRemove(kim, map[string]any{"account": "kims", "confirm": "kims"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused her own account: %v", err)
	}
	if slices.Contains(paths.ListAccounts(r.home), "kims") || !slices.Contains(paths.ListAccounts(r.home), "main") {
		t.Fatalf("accounts here: %v", paths.ListAccounts(r.home))
	}
}
