package daemon

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
)

// warning.dismiss, served by the daemon, hides the warning from requests.view: its warnings are the reads' own.
func TestTheDaemonDismissesAWarningItHas(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	if err := db.SetLoginNeed(d.db, "alpha", db.LoginNeed{Since: 100, Unusable: "billing_error"}); err != nil {
		t.Fatal(err)
	}
	has := func() bool {
		rows := call(t, c, "requests.view", "{}")["result"].(map[string]any)["alerts"].([]any)
		for _, r := range rows {
			if r := r.(map[string]any); r["source"] == "machine" && r["id"] == "login:alpha" {
				return true
			}
		}
		return false
	}
	if !has() {
		t.Fatal("no warning to dismiss")
	}
	if r := call(t, c, "warning.dismiss", `{"id":"login:alpha"}`); r["result"] == nil {
		t.Fatal(fmt.Sprint(r))
	}
	if has() {
		t.Fatal("still listed after its dismissal")
	}
}

// A member dismisses their own GitHub warning and no other, and their answer stays out of the owner's decisions.
func TestAMemberDismissesOnlyTheirOwnGitHubWarning(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	person, code := member(t, d, "Mira")
	device := joinAs(t, d, code, "member-phone", "ios", "")["result"].(map[string]any)
	other := helloAs(t, d, device["token"].(string))
	if _, err := githubconn.Apply(d.db, person, "box", githubconn.Event{Kind: githubconn.Report, Present: true,
		Who: github.Who{ID: 42, Login: "example"}, Check: "refused", At: 10}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetLoginNeed(d.db, "alpha", db.LoginNeed{Since: 100, Unusable: "billing_error"}); err != nil {
		t.Fatal(err)
	}
	rows := func(client *wsClient, section string) int {
		t.Helper()
		return len(rpcAs(client, "requests.view", `{}`)["result"].(map[string]any)[section].([]any))
	}
	if rows(other, "alerts") != 1 {
		t.Fatal("no warning to dismiss")
	}
	if r := rpcAs(other, "warning.dismiss", `{"id":"login:alpha","request_id":"owners"}`); r["error"] == nil {
		t.Fatalf("a member dismissed the owner's warning: %v", r)
	}
	if r := rpcAs(other, "warning.dismiss", `{"id":"github:`+person+`@box","request_id":"own"}`); r["result"] == nil {
		t.Fatal(r)
	}
	if rows(other, "alerts") != 0 || rows(other, "decided") != 1 {
		t.Fatal("the member's dismissal is not theirs")
	}
	if rows(owner, "alerts") != 1 || rows(owner, "decided") != 0 {
		t.Fatal("the member's dismissal reached the owner")
	}
}
