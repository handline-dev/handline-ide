package adminwrites

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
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
	if last, _ := res.(map[string]any)["last_action"].(map[string]any); last["state"] != "running" || last["kind"] != actions.KindGitHub {
		t.Fatalf("the list carries the connection as running, beside the login: %v", res)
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
	if act, _ := res["action"].(map[string]any); act["kind"] != "github" || act["state"] != "running" || act["id"] == nil {
		t.Fatalf("the result names the started action: %v", res["action"])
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

// boxRemote is a runner whose GitHub logins wait.
type boxRemote struct {
	dropped *[]string
	no      error // what a drop answers
}

func (boxRemote) Start(node, person, id string) (ghlogin.Login, error) {
	return ghlogin.Login{ID: id, URL: "https://github.com/login/device", Code: "WXYZ-9876"}, nil
}
func (boxRemote) State(_, _, id string) (ghlogin.Login, error) {
	return ghlogin.Login{ID: id, State: ghlogin.Waiting}, nil
}
func (boxRemote) Cancel(string, string, string) (string, error) { return ghlogin.Cancelled, nil }
func (b boxRemote) Drop(node, person string) error {
	*b.dropped = append(*b.dropped, node+"/"+person)
	return b.no
}

// A person connects GitHub on a runner shared with them, not on another person's unshared machine, and the list names each
// connection with the machine it is on, a runner's as its heartbeat names it.
func TestAPersonConnectsGitHubOnARunner(t *testing.T) {
	r := loginRig(t)
	r.e.GitHub = &ghlogin.Manager{Home: r.e.Home, Self: "n-here", Remote: boxRemote{dropped: new([]string)}, Every: time.Hour}
	t.Cleanup(r.e.GitHub.Close)
	if _, err := githubconn.Apply(r.e.DB, "p2", "n-box", githubconn.Event{Kind: githubconn.Report, Present: true, Who: github.Who{ID: 42, Login: "kim-gh"}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)",
		"INSERT INTO nodes(id, joined_at, person, share) VALUES('n-box', 1, 1, 'team'), ('n-lees', 1, 3, NULL)"} {
		if _, err := r.e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owners.KeepShare(protected.New(r.e.Home), "n-box", owners.ShareRecord{Person: "p1", State: owners.ShareApproved, By: "p1", At: 1}); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	if _, err := r.e.githubConnect(kim, map[string]any{"request_id": "g0", "machine": "n-lees"}); refusalGate(err) != "role" {
		t.Fatalf("Kim connected on Lee's machine: %v", err)
	}
	_, _ = r.e.githubConnect(kim, map[string]any{"request_id": "g1", "machine": "n-box"})
	if l := r.e.GitHub.Of("p2"); l == nil || l.Machine != "n-box" || l.State != ghlogin.Waiting {
		t.Fatalf("Kim's login: %+v", l)
	}
	res, err := r.e.githubList(kim, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := res.(map[string]any)
	conns := got["connections"].([]map[string]any)
	if len(conns) != 1 || conns[0]["machine"] != "n-box" || conns[0]["login"] != "kim-gh" || got["login"].(map[string]any)["machine"] != "n-box" {
		t.Fatalf("Kim's list: %v", got)
	}
}

// A person disconnects their own GitHub on the machine named, here or on a runner, and nothing else: not another person's, nor a login
// that is not the one connected there. Their login waiting there ends too, which would connect them again.
func TestAPersonDisconnectsTheirOwnGitHubOnOneMachine(t *testing.T) {
	r := loginRig(t)
	t.Setenv("HOME", t.TempDir()) // the stand-in gh waits here for an authorization that never comes
	bin, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	var dropped, changed []string
	r.e.GitHub = &ghlogin.Manager{Home: r.e.Home, GH: bin, Self: "n-here", Remote: boxRemote{dropped: &dropped}}
	t.Cleanup(r.e.GitHub.Close)
	r.e.GitHubDrop = func(node, person string, through int64) {
		if node == "n-here" {
			if err := r.e.GitHub.DropLocal(person, &through); err != nil {
				t.Fatal(err)
			}
			return
		}
		dropped = append(dropped, node+"/"+person)
	}
	for person, w := range map[string]github.Who{"p1": {ID: 41, Login: "own-gh"}, "p2": {ID: 42, Login: "kim-gh"},
		"p3": {ID: 43, Login: "lee-gh"}} {
		dir, err := github.Pending(r.e.Home, person)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "hosts.yml"), []byte("github.com:\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := github.Keep(r.e.Home, person, dir, w); err != nil {
			t.Fatal(err)
		}
		if _, err := githubconn.Apply(r.e.DB, person, "n-here", githubconn.Event{Kind: githubconn.Report, Present: true, Who: w}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := githubconn.Apply(r.e.DB, "p2", "n-box", githubconn.Event{Kind: githubconn.Report, Present: true, Who: github.Who{ID: 42, Login: "kim-gh"}}); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "device", Key: "p2", Person: "p2"}}
	r.e.registerGitHub(r.srv)
	ask := func(login, node string) error {
		_, err := r.e.githubDisconnect(kim, map[string]any{"login": login, "machine": node, "request_id": "d"})
		return err
	}
	if err := ask("lee-gh", "n-here"); refusalGate(err) != "role" {
		t.Fatalf("Kim disconnected Lee: %v", err)
	}
	for _, x := range [][2]string{{"old-gh", "n-here"}, {"kim-gh", "n-none"}} {
		if e, ok := errors.AsType[*rpc.Error](ask(x[0], x[1])); !ok || e.RPCCode != rpc.NotFound {
			t.Fatalf("%v, which is not connected: %v", x, e)
		}
	}
	if len(github.Connections(r.e.Home)) != 3 || len(dropped) != 0 {
		t.Fatalf("a refused call disconnected: %v %v", github.Connections(r.e.Home), dropped)
	}

	_ = ask("kim-gh", "n-box")
	if len(github.Connections(r.e.Home)) != 3 || !slices.Equal(dropped, []string{"n-box/p2"}) {
		t.Fatalf("after n-box: here %v, dropped %v", github.Connections(r.e.Home), dropped)
	}

	attempt, err := githubconn.Begin(r.e.DB, "p2", "n-here", time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.GitHub.StartWithID("p2", attempt.Attempt); err != nil {
		t.Fatal(err)
	}
	r.e.GitHub.Changed = func(person string) { changed = append(changed, person) }
	_ = ask("kim-gh", "n-here")
	if _, ok := github.Connected(r.e.Home, "p2"); ok {
		t.Fatal("Kim is still connected here")
	}
	if _, ok := github.Connected(r.e.Home, "p3"); !ok {
		t.Fatal("Lee's connection went with Kim's")
	}
	if l := r.e.GitHub.Of("p2"); l.State != ghlogin.Cancelled {
		t.Fatalf("Kim's waiting login: %+v", l)
	}
	if len(dropped) != 1 {
		t.Fatalf("a drop here reached a runner: %v", dropped)
	}

	changed = nil // the founder has no login waiting, whose end would tell too
	res := r.result(r.one("github.disconnect", `{"login":"own-gh","machine":"n-here","request_id":"d1"}`))
	if _, ok := github.Connected(r.e.Home, "p1"); ok || res["accepted"] != true {
		t.Fatalf("the founder's: %v, changed %v", res, changed)
	}

	row, err := githubconn.Get(r.e.DB, "p2", "n-box")
	if err != nil || row.State != githubconn.Disconnecting {
		t.Fatalf("the offline device remains disconnecting: %+v, %v", row, err)
	}
}
