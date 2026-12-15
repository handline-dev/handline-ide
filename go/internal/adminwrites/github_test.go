package adminwrites

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person connects their own GitHub: an agent, which is no person, is refused, and another person may not cancel their login. The
// handlers run outside a served call, so a reply's record fails after the work it answers: the login is what counts.
func TestAPersonConnectsTheirOwnGitHub(t *testing.T) {
	r := loginRig(t)
	t.Setenv("HOME", t.TempDir()) // the stand-in gh waits here for an authorization that never comes
	bin, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	r.e.GitHub = &ghlogin.Manager{Home: r.e.Home, GH: bin}
	t.Cleanup(r.e.GitHub.Close)
	agent := &rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: "a5"}}
	if _, err := r.e.githubConnect(agent, map[string]any{"request_id": "g0"}); refusalGate(err) != "role" {
		t.Fatalf("an agent connected GitHub: %v", err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	_, _ = r.e.githubConnect(kim, map[string]any{"request_id": "g1"})
	l := r.e.GitHub.Of("p2")
	if l == nil || l.State != ghlogin.Waiting {
		t.Fatalf("Kim's login: %+v", l)
	}
	if _, err := r.e.githubConnect(kim, map[string]any{"request_id": "g2"}); refusalGate(err) != "state" {
		t.Fatalf("a second login while one waits: %v", err)
	}
	lee := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p3", Person: "p3"}}
	if _, err := r.e.githubConnectCancel(lee, map[string]any{"login_id": l.ID, "request_id": "c1"}); refusalGate(err) != "role" {
		t.Fatalf("Lee cancelled Kim's login: %v", err)
	}
	res, err := r.e.githubList(kim, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := res.(map[string]any); got["login"].(map[string]any)["state"] != ghlogin.Waiting || len(got["connections"].([]map[string]any)) != 0 {
		t.Fatalf("Kim's list: %v", got)
	}
	_, _ = r.e.githubConnectCancel(kim, map[string]any{"login_id": l.ID, "request_id": "c2"})
	if l := r.e.GitHub.Of("p2"); l.State != ghlogin.Cancelled {
		t.Fatalf("Kim's cancelled login: %+v", l)
	}
}

// github.connect's reply gives the page and code, and its kept record holds neither: a retry gets them from the login while it waits.
func TestGitHubConnectKeepsNoCodeInItsRecord(t *testing.T) {
	r := loginRig(t)
	t.Setenv("HOME", t.TempDir())
	bin, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	r.e.GitHub = &ghlogin.Manager{Home: r.e.Home, GH: bin}
	t.Cleanup(r.e.GitHub.Close)
	r.e.registerGitHub(r.srv)
	res := r.result(r.one("github.connect", `{"request_id":"g1"}`))
	if res["device_code"] != "ABCD-1234" || res["url"] != "https://github.com/login/device" {
		t.Fatalf("the reply: %v", res)
	}
	var kept string
	if err := r.e.DB.QueryRow("SELECT reply FROM rpc_replies WHERE request_id = 'g1'").Scan(&kept); err != nil || strings.Contains(kept, "ABCD") ||
		strings.Contains(kept, "github.com/login") {
		t.Fatalf("the kept reply holds the code or page: %q (%v)", kept, err)
	}
	again := r.result(r.one("github.connect", `{"request_id":"g1"}`))
	if again["replayed"] != true || again["device_code"] != "ABCD-1234" {
		t.Fatalf("a retry while the login waits: %v", again)
	}
}
