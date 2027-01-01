package nodes

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// A login on another machine is refused, with a plain reason, before anything is asked of it: one never heard, one offline. A runner's answers reach weblogin as it takes them: a call it does not know is a Handline too old for it, a login it
// does not know is unknown, and its refusal is told as it is.
func TestALoginElsewhereIsRefusedWithAPlainReason(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	reason := func(node string) string {
		_, err := Logins{R: r}.Start(node, "main", "claude")
		var no *weblogin.Refusal
		if !errors.As(err, &no) {
			t.Fatalf("%s: not a refusal: %v", node, err)
		}
		return no.Reason
	}
	if got := reason("n9"); got != "n9 is offline: log in there once it is back" {
		t.Fatal(got)
	}
	if got := reason("n1"); !strings.Contains(got, "is offline") {
		t.Fatal(got)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v0"}}
	r.links["n1"] = nil
	if got := reason("n1"); got != "box runs a Handline too old to log in another person's account: update it first" {
		t.Fatal(got)
	}
	old := loginErr("box", rpc.BadRequestError("no such method: runner.login.start", "method", rpc.NoSuchMethod))
	if no := (*weblogin.Refusal)(nil); !errors.As(old, &no) || no.Reason != "box runs a Handline too old to log in from here: update it first" {
		t.Fatalf("%v", old)
	}
	if got := loginErr("box", rpc.NotFoundError("no such login")); !errors.Is(got, weblogin.ErrUnknown) {
		t.Fatalf("%v", got)
	}
	said := loginErr("box", rpc.Refused("codex is not installed", "state", ""))
	if no := (*weblogin.Refusal)(nil); !errors.As(said, &no) || no.Reason != "codex is not installed" {
		t.Fatalf("%v", said)
	}
	if other := errors.New("link down"); !errors.Is(loginErr("box", other), other) {
		t.Fatal("another error is kept as it is")
	}
}

// Logging an account out of the other machines asks each runner up whose heartbeat named a folder of it. One offline that named one,
// or one of the cluster not heard from since the master started, may still hold it, and is told; a removed person's machine left with
// them, and is not asked.
func TestAnAccountIsLoggedOutWhereAHeartbeatNamedIt(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at, join_state) VALUES(2, 'Kim', 'member', 0, 1, 'removing')",
		"INSERT INTO nodes(id, joined_at, person) VALUES('n2', 1, 1), ('n3', 1, 2), ('n4', 1, 1)"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1"}, accounts: map[string]string{"kims": "kims", "kims-old": "kims", "x": "ours"}}
	r.links["n1"] = nil
	r.beats["n2"] = heard{at: time.Unix(1, 0), accounts: map[string]string{"k": "kims"}}
	r.beats["n3"] = heard{at: time.Unix(1, 0), accounts: map[string]string{"k": "kims"}}
	there, errs := r.logOutPlan("kims")
	if len(there) != 1 || !slices.Equal(there["n1"], []string{"kims", "kims-old"}) {
		t.Fatalf("asked: %v", there)
	}
	said := fmt.Sprint(errs)
	if len(errs) != 2 || !strings.Contains(said, " is offline, so kims is still logged in there") ||
		!strings.Contains(said, " has not been heard from since Handline started here") {
		t.Fatalf("%v", errs)
	}
	delete(r.beats, "n2")
	r.beats["n4"] = heard{at: now} // its hello, before a heartbeat
	if there, errs := r.logOutPlan("other"); len(there) != 0 || len(errs) != 2 {
		t.Fatalf("a hello alone names no folders: %v %v", there, errs)
	}
	r.beats["n4"] = heard{at: now, accounts: map[string]string{}}
	if there, errs := r.logOutPlan("other"); len(there) != 0 || len(errs) != 1 {
		t.Fatalf("an account no machine named: %v %v", there, errs)
	}
	r.logins["n1/cx"] = true // a login begun there, which no heartbeat names yet
	if there, _ := r.logOutPlan("cx"); !slices.Equal(there["n1"], []string{"cx"}) {
		t.Fatalf("a login begun there: %v", there)
	}
}

// A folder a runner marks as made by a master's login is the account it is named after only when this master began that login there,
// or the account is kept for the machine's person: the mark alone, which any machine can write, claims no one's account.
func TestAFolderIsALoginsOnlyWhenTheMasterKnowsIt(t *testing.T) {
	r := registry(t)
	if _, err := r.DB.Exec(`INSERT INTO accounts(name, owner, created_at, folder) VALUES('kims', 'p2', 0, 'f1'), ('main', 'p1', 0, 'f2')`); err != nil {
		t.Fatal(err)
	}
	r.logins["n1/main"] = true
	for _, c := range []struct {
		node, person string
		a            runner.BeatAccount
		want         string
	}{
		{"n1", "p2", runner.BeatAccount{Name: "kims", MasterLogin: true}, "kims"}, // kept for the machine's person
		{"n1", "p2", runner.BeatAccount{Name: "kims"}, ""},                        // not marked
		{"n1", "p3", runner.BeatAccount{Name: "main", MasterLogin: true}, "main"}, // begun here, on another's machine
		{"n2", "p3", runner.BeatAccount{Name: "main", MasterLogin: true}, ""},     // begun on another machine
		{"n2", "p3", runner.BeatAccount{Name: "kims", MasterLogin: true}, ""},     // another person's account
		{"n2", "", runner.BeatAccount{Name: "kims", MasterLogin: true}, ""},       // nobody's machine
	} {
		if got := r.loginOf(c.node, c.person, c.a); got != c.want {
			t.Errorf("%s of %s, %+v: %q, want %q", c.node, c.person, c.a, got, c.want)
		}
	}
}

// A folder of another vendor than Claude is an account only when it is that account's login folder on that machine: not one of the
// account's own name, another machine's, nor one left by an account removed whose name another took.
func TestACodexFolderIsTheAccountWhoseLoginFolderItIs(t *testing.T) {
	r := registry(t)
	add := func(folder string) {
		storetest.Exec(t, r.DB, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('my-cx', 'p1', 0, ?)", folder)
	}
	begun := func(node string) string {
		t.Helper()
		got, err := team.NewLoginFolder(r.DB, node, "my-cx")
		if err != nil || got == "" {
			t.Fatalf("%q, %v", got, err)
		}
		return got
	}
	says := func(when, node, folder, want string) {
		t.Helper()
		if got := r.loginOf(node, "p1", runner.BeatAccount{Name: folder, Vendor: "codex", MasterLogin: true}); got != want {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	add("f1")
	says("no login begun", "n1", "my-cx", "")
	first := begun("n1")
	if begun("n1") != first {
		t.Fatal("a login again goes in another folder")
	}
	says("its login", "n1", first, "my-cx")
	says("a folder of its name", "n1", "my-cx", "")
	begun("n2")
	says("another machine's", "n2", first, "")
	storetest.Exec(t, r.DB, "DELETE FROM accounts WHERE name = 'my-cx'")
	says("its account is gone", "n1", first, "")
	add("f2")
	says("left by the account before", "n1", first, "")
	own := begun("n1")
	says("its own", "n1", own, "my-cx")
	r.Hear("n1", runner.Beat{Version: "v1"}, time.Now()) // names none: the login waits, begun before the master started
	if there, _ := r.logOutPlan("my-cx"); !slices.Equal(there["n1"], []string{own}) {
		t.Errorf("logged out of %v", there)
	}
	says("left by the account before, its own begun", "n1", first, "")
}

// Which accounts are logged in on a runner is not known (nil) until its first heartbeat, its hello included; one naming none says none.
func TestARunnersAccountsAreUnknownUntilItsFirstHeartbeat(t *testing.T) {
	r := registry(t)
	if got := r.Accounts("n1"); got != nil {
		t.Fatalf("nothing heard: %v", got)
	}
	r.beats["n1"] = heard{at: time.Now()} // its hello
	if got := r.Accounts("n1"); got != nil {
		t.Fatalf("its hello alone: %v", got)
	}
	r.Hear("n1", runner.Beat{Version: "v1"}, time.Now())
	if got := r.Accounts("n1"); got == nil || len(got) != 0 {
		t.Fatalf("a heartbeat naming none: %v", got)
	}
}

// Logging an account out of one runner is refused, with a plain reason, before anything is asked of it: the runner offline, not heard
// yet, or with no heartbeat naming the account logged in, though a login of it was begun there.
func TestALogoutOfOneRunnerIsRefusedWhereNothingIsLoggedIn(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	storetest.Exec(t, r.DB, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('my-cx', 'p1', 0, 'f1')")
	if _, err := team.NewLoginFolder(r.DB, "n1", "my-cx"); err != nil {
		t.Fatal(err)
	}
	reason := func(node string) string {
		t.Helper()
		var no *weblogin.Refusal
		if err := (Logins{R: r}).LogOutOn(node, "my-cx"); !errors.As(err, &no) {
			t.Fatalf("%s: not a refusal: %v", node, err)
		}
		return no.Reason
	}
	if got := reason("n9"); !strings.Contains(got, "is offline") {
		t.Fatal(got)
	}
	r.beats["n1"] = heard{at: now}
	r.links["n1"] = nil
	if got := reason("n1"); !strings.Contains(got, "has not been heard from yet") {
		t.Fatal(got)
	}
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	if got := reason("n1"); got != "my-cx is not logged in on box" {
		t.Fatal(got)
	}
}

func TestAFolderLoggedOutIsNoLongerHeardLoggedIn(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('my-cx', 'p1', 0, 'f1')")
	r.Hear("n1", runner.Beat{Accounts: []runner.BeatAccount{{Name: "my-cx", Dir: "accounts/k1/.claude"}}}, time.Now())
	before := r.LoggedIn()
	r.heardLoggedOut("n1", "my-cx")
	if !slices.Contains(before["my-cx"], "n1") || len(r.LoggedIn()["my-cx"]) != 0 || r.Accounts("n1")["my-cx"] != "" {
		t.Fatalf("before %v, after %v %v", before, r.LoggedIn(), r.Accounts("n1"))
	}
}
