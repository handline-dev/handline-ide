package adminwrites

import (
	"errors"
	"testing"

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

// A member adds an account of their own, which is kept for them, and logs it in on their own machine; on the owner's machine, or with
// the owner's account or login, they are refused. The handlers run outside a served call here, so a reply's record fails after the
// work it answers: the account row and the login are what count.
func TestAMemberLogsInTheirOwnAccountOnlyOnTheirOwnMachine(t *testing.T) {
	r := loginRig(t)
	r.e.Logins.Self = "n-master"
	if _, err := r.e.DB.Exec(`INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0);
		INSERT INTO nodes(id, person, joined_at) VALUES('n-master', 1, 0)`); err != nil {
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
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "request_id": "l1"}); refusalGate(err) != "role" {
		t.Fatalf("Kim logged in on the owner's machine: %v", err)
	}
	if r.e.Logins.Of("kims") != nil {
		t.Fatal("a refused login started")
	}
	if _, err := r.e.DB.Exec("UPDATE nodes SET person = 2 WHERE id = 'n-master'"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "main", "request_id": "l2"}); refusalGate(err) != "role" {
		t.Fatalf("Kim logged in the owner's account: %v", err)
	}
	if _, err := r.e.accountLogin(kim, map[string]any{"account": "kims", "request_id": "l3"}); refusalGate(err) != "" {
		t.Fatalf("Kim was refused a login on her own machine: %v", err)
	}
	if l := r.e.Logins.Of("kims"); l == nil || l.State != "waiting" {
		t.Fatalf("Kim's login on her own machine: %+v", l)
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
