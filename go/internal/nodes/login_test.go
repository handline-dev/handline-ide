package nodes

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/internal/runner"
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
	if got := reason("n1"); !strings.Contains(got, "cannot log in another person's account: update it first") {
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
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Kim', 'member', 0, 1)",
		"INSERT INTO nodes(id, joined_at, working, person) VALUES('n2', 1, 1, 1), ('n3', 1, 1, 2), ('n4', 1, 1, 1)"} {
		if _, err := r.DB.Exec(q); err != nil {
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
	r.logins["n1/cx"] = true // a codex login begun there, which no heartbeat names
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
