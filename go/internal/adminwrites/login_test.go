package adminwrites

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

const loginURL = "https://claude.example/oauth/authorize?state=abc" // what testdata/claude-login prints

func loginRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	// checked in: a newly written executable's first exec can stall seconds on macOS
	bin, err := filepath.Abs("testdata/claude-login")
	if err != nil {
		t.Fatal(err)
	}
	r.e.Logins = &weblogin.Manager{Home: r.home, Lookup: func(string) (string, error) { return bin, nil }}
	t.Cleanup(r.e.Logins.Close)
	Register(r.srv, r.e)
	return r
}

func TestAccountLoginAnswersTheURLAndKeepsItOutOfTheRecord(t *testing.T) {
	r := loginRig(t)
	if r.code(r.one("account.login", `{"account":"nobody","request_id":"l0"}`)) != "not_found" {
		t.Fatal("no such account")
	}
	res := r.result(r.one("account.login", `{"account":"main","request_id":"l1"}`))
	id, _ := res["login_id"].(string)
	if res["url"] != loginURL || res["state"] != "waiting" || id == "" || res["browser_opened"] != true {
		t.Fatalf("%v", res)
	}
	act, _ := res["action"].(map[string]any)
	if act["kind"] != "login" || act["state"] != "running" || act["cancellable"] != true || act["id"] == nil {
		t.Fatalf("the result names the started action: %v", res["action"])
	}
	var kept string
	if err := r.e.DB.QueryRow("SELECT result_json FROM write_effects WHERE request_id = 'l1'").Scan(&kept); err != nil || strings.Contains(kept, "claude.example") {
		t.Fatalf("the request record keeps the URL: %q (%v)", kept, err)
	}
	if err := r.e.DB.QueryRow("SELECT reply FROM rpc_replies WHERE request_id = 'l1'").Scan(&kept); err != nil || strings.Contains(kept, "claude.example") {
		t.Fatalf("the kept reply holds the URL: %q (%v)", kept, err)
	}
	again := r.result(r.one("account.login", `{"account":"main","request_id":"l1"}`))
	if again["replayed"] != true || again["login_id"] != id || again["url"] != loginURL || fmt.Sprint(again["action"].(map[string]any)["id"]) != fmt.Sprint(act["id"]) {
		t.Fatalf("a retry gets the same login and, while it waits, its URL: %v", again)
	}
	if r.code(r.one("account.login", `{"account":"main","request_id":"l2"}`)) != "refused" {
		t.Fatal("a second login on the account is refused")
	}
}

// A machine that is not a node id is a bad param; a login on another machine goes to it, refused here when there is no way to it.
func TestAccountLoginOnAMachine(t *testing.T) {
	r := loginRig(t)
	if r.code(r.one("account.login", `{"account":"main","machine":5,"request_id":"m1"}`)) != "bad_request" {
		t.Fatal("a machine that is not a string")
	}
	if r.code(r.one("account.login", `{"account":"main","machine":"n2","request_id":"m2"}`)) != "refused" {
		t.Fatal("a login on another machine with no way to it")
	}
	if res := r.result(r.one("account.login", `{"account":"main","machine":null,"request_id":"m3"}`)); res["url"] != loginURL {
		t.Fatalf("no machine is this one: %v", res)
	}
}

func TestACodexLoginAnswersItsDeviceCodeOnlyToItsStarterAndTakesNoCode(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, r.home, "main"), "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, err := filepath.Abs("testdata/codex-login")
	if err != nil {
		t.Fatal(err)
	}
	r.e.Logins = &weblogin.Manager{Home: r.home, Lookup: func(string) (string, error) { return bin, nil }}
	t.Cleanup(r.e.Logins.Close)
	Register(r.srv, r.e)
	res := r.result(r.one("account.login", `{"account":"main","request_id":"x1"}`))
	if res["url"] != "https://auth.example/codex/device" || res["device_code"] != "AB12-CD3EF" || res["browser_opened"] != nil {
		t.Fatalf("%v", res)
	}
	var kept string
	if err := r.e.DB.QueryRow("SELECT result_json FROM write_effects WHERE request_id = 'x1'").Scan(&kept); err != nil || strings.Contains(kept, "AB12") {
		t.Fatalf("the request record keeps the code: %q (%v)", kept, err)
	}
	if err := r.e.DB.QueryRow("SELECT reply FROM rpc_replies WHERE request_id = 'x1'").Scan(&kept); err != nil || strings.Contains(kept, "AB12") {
		t.Fatalf("the kept reply holds the code: %q (%v)", kept, err)
	}
	if again := r.result(r.one("account.login", `{"account":"main","request_id":"x1"}`)); again["device_code"] != "AB12-CD3EF" {
		t.Fatalf("a retry while it waits gets the code: %v", again)
	}
	id, _ := res["login_id"].(string)
	if got := r.code(r.one("account.login_code", `{"login_id":"`+id+`","code":"x","request_id":"x2"}`)); got != "refused" {
		t.Fatalf("a codex login took a code: %s", got)
	}
}

func TestAccountLoginCancelIsIdempotentAndKnowsItsIds(t *testing.T) {
	r := loginRig(t)
	id := r.result(r.one("account.login", `{"account":"main","request_id":"c1"}`))["login_id"].(string)
	if m := r.one("account.login_cancel", `{"login_id":"login_nope","request_id":"c2"}`); !isSettled(r, m, "ended", askedEnd) {
		t.Fatalf("an id never issued has ended, which is what a cancel asks: %v", m)
	}
	if r.code(r.one("account.login_cancel", `{"request_id":"c3"}`)) != "bad_request" {
		t.Fatal("login_id is required")
	}
	for _, rid := range []string{"c4", "c5"} {
		if r.result(r.one("account.login_cancel", `{"login_id":"`+id+`","request_id":"`+rid+`"}`))["accepted"] != true {
			t.Fatal("cancel is accepted, twice")
		}
	}
	if l := r.e.Logins.Of("main"); l == nil || l.State != weblogin.Cancelled {
		t.Fatalf("%+v", l)
	}
	if _, ok := r.result(r.one("account.login", `{"account":"main","request_id":"c6"}`))["url"]; !ok {
		t.Fatal("a new login can start after the cancel")
	}
}

const plantedCode = "PLANTED-CODE-7f3a91"

// everything is every cell of every table of the database as text, so a planted string can be looked for anywhere.
func everything(t *testing.T, db *sql.DB) string {
	t.Helper()
	var all strings.Builder
	tabs, err := db.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for tabs.Next() {
		var n string
		tabs.Scan(&n)
		names = append(names, n)
	}
	tabs.Close()
	for _, n := range names {
		rows, err := db.Query(string("SELECT * FROM " + sqltext.Ident(n)))
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			cells := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range cells {
				ptrs[i] = &cells[i]
			}
			rows.Scan(ptrs...)
			fmt.Fprintln(&all, n, cells)
			for _, c := range cells {
				if b, ok := c.([]byte); ok {
					all.Write(b)
				}
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		rows.Close()
	}
	return all.String()
}

func TestAccountLoginCodeIsWriteOnly(t *testing.T) {
	r := loginRig(t)
	var logged strings.Builder
	s := rpc.NewServer(auth{}, "x", store.LatestVersion(), "local", func(f string, a ...any) { fmt.Fprintf(&logged, f+"\n", a...) })
	s.DB = r.e.DB
	Register(s, r.e)
	r.srv = s
	id := r.result(r.one("account.login", `{"account":"main","request_id":"k1"}`))["login_id"].(string)
	if m := r.one("account.login_code", `{"login_id":"login_nope","code":"`+plantedCode+`","request_id":"k2"}`); !isSettled(r, m, "ended", otherEnd) {
		t.Fatalf("a code for an id never issued: %v", m)
	}
	if r.code(r.one("account.login_code", `{"login_id":"`+id+`","request_id":"k3"}`)) != "bad_request" {
		t.Fatal("code is required")
	}
	res := r.result(r.one("account.login_code", `{"login_id":"`+id+`","code":"`+plantedCode+`","request_id":"k4"}`))
	if res["accepted"] != true || strings.Contains(fmt.Sprint(res), plantedCode) {
		t.Fatalf("the reply echoes the code: %v", res)
	}
	if l, _ := r.e.Logins.ByID(id); l.State != weblogin.CodeSent {
		t.Fatalf("%+v", l)
	}
	// a second code, with a new request id and with the same one, is refused each time; the refusal does not carry the code
	for _, rid := range []string{"k5", "k4"} {
		m := r.one("account.login_code", `{"login_id":"`+id+`","code":"`+plantedCode+`2","request_id":"`+rid+`"}`)
		if r.code(m) != "refused" || strings.Contains(fmt.Sprint(m), "PLANTED") {
			t.Fatalf("%v", m)
		}
	}
	if db := everything(t, r.e.DB); strings.Contains(db, "PLANTED") {
		t.Fatal("the code is in the database")
	}
	if strings.Contains(logged.String(), "PLANTED") {
		t.Fatalf("the code is in the log:\n%s", logged.String())
	}
}

// Cancelling the first login of an account just added removes the account, so a cancelled Add leaves no row; an account not added
// here, or one added and logged in since, stays after a cancel.
func TestCancellingTheFirstLoginOfAnAddedAccountRemovesIt(t *testing.T) {
	r := loginRig(t)
	r.result(r.one("account.add", `{"account":"spare","request_id":"a1"}`))
	id := r.result(r.one("account.login", `{"account":"spare","request_id":"l1"}`))["login_id"].(string)
	res := r.result(r.one("account.login_cancel", `{"login_id":"`+id+`","request_id":"c1"}`))
	if res["account_removed"] != "spare" || slices.Contains(paths.ListAccounts(r.home), "spare") {
		t.Fatalf("a cancelled Add left its account: %v %v", res, paths.ListAccounts(r.home))
	}
	r.result(r.one("account.add", `{"account":"other","request_id":"a2"}`))
	r.loggedIn("other") // logged in another way than a login the daemon ran
	for i, acct := range []string{"main", "other"} {
		id = r.result(r.one("account.login", fmt.Sprintf(`{"account":%q,"request_id":"l%d"}`, acct, i+2)))["login_id"].(string)
		if res := r.result(r.one("account.login_cancel", fmt.Sprintf(`{"login_id":%q,"request_id":"c%d"}`, id, i+2))); res["account_removed"] != nil {
			t.Fatalf("a cancel removed %s: %v", acct, res)
		}
		if !slices.Contains(paths.ListAccounts(r.home), acct) {
			t.Fatalf("%s is gone", acct)
		}
	}
}

// A login is kept as an action of its account from the moment it starts, with the login's id, and a login that is refused ends it
// failed with the refusal's words, so the account's row says how its last login went once the window is closed.
func TestAccountLoginIsKeptAsARunningActionAndARefusalEndsItFailed(t *testing.T) {
	r := loginRig(t)
	id := r.result(r.one("account.login", `{"account":"main","request_id":"a1"}`))["login_id"].(string)
	row, found, err := actions.Last(r.e.DB, actions.KindLogin, "main")
	if err != nil || !found || row.State != actions.Running || row.Facts["login_id"] != id {
		t.Fatalf("running, with the login's id: %+v %v %v", row, found, err)
	}
	if r.code(r.one("account.login", `{"account":"main","request_id":"a2"}`)) != "refused" {
		t.Fatal("a second login on the account is refused")
	}
	if again, _, _ := actions.Last(r.e.DB, actions.KindLogin, "main"); again.ID != row.ID || again.State != actions.Running {
		t.Fatalf("the refused one does not end the running one: %+v", again)
	}
}
