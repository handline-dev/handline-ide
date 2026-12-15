package nodes

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

// A runner's logins are known to a master started while the runner sleeps, until its own heartbeat says otherwise.
func TestARunnersLoginsOutliveTheMaster(t *testing.T) {
	r, add, remove := removal(t)
	storetest.Exec(t, r.DB, "INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_n1', 1, 'box', 'h1', 1)")
	storetest.Exec(t, r.DB, "UPDATE nodes SET device = 'dev_n1' WHERE id = 'n1'")
	add("kims", "claude")
	a := runner.BeatAccount{Name: "kims", Email: "kim@example.com", MasterLogin: true, Dir: "accounts/.unregistered/kims/.claude"}
	r.logins["n1/kims"] = true
	r.Hear("n1", runner.Beat{Accounts: []runner.BeatAccount{a}}, time.Now())
	r.keepLogins("n1")
	want := map[string][]string{"kims": {"n1"}}
	if got := r.LoggedIn(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("heard: %v", got)
	}
	again := New(r.DB, r.Home)
	if got := again.LoggedIn(); !maps.EqualFunc(got, want, slices.Equal) {
		t.Fatalf("the master started again has %v", got)
	}
	if in, known := (team.Logins{Home: r.Home, Runners: again.LoggedIn}).State("kims"); !in || !known {
		t.Fatalf("logged in %v, known %v", in, known)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET device = NULL WHERE id = 'n1'")
	if got, heard := again.LoggedIn(), r.LoggedIn(); len(got) != 0 || len(heard) != 0 {
		t.Fatalf("a machine whose device was revoked has %v, heard before that %v", got, heard)
	}
	storetest.Exec(t, r.DB, "UPDATE nodes SET device = 'dev_n1' WHERE id = 'n1'")
	again.Hear("n1", runner.Beat{}, time.Now())
	if got := again.LoggedIn(); len(got) != 0 {
		t.Fatalf("its heartbeat names none, and it has %v", got)
	}
	remove("kims")
	add("kims", "claude")
	if got := New(r.DB, r.Home).LoggedIn(); len(got) != 0 {
		t.Fatalf("another account under the name has %v", got)
	}
}

// An ask to read an account goes once, to the runner that reads it, and is refused where the master reads it or no machine is up.
func TestAnAskToReadGoesToTheRunnerThatReadsTheAccount(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Polled = func(acct string) bool { return acct == "main" }
	keys := map[string]string{}
	for _, name := range []string{"main", "alpha"} {
		if _, err := r.DB.Exec("INSERT INTO accounts(name, owner, created_at) VALUES(?, 'p1', 0)", name); err != nil {
			t.Fatal(err)
		}
		keys[name] = r.accountKeys()[name]
	}
	b := runner.Beat{Accounts: []runner.BeatAccount{{Name: "m", Email: "m@example.com", Dir: "m"}, {Name: "a", Email: "a@example.com", Dir: "a"}}}
	boards := map[string]string{"m": "main", "a": "alpha"}
	r.links["n1"] = nil
	r.beats["n1"] = heard{at: now, beat: b, accounts: boards, keys: map[string]string{"m": keys["main"], "a": keys["alpha"]}}
	if r.AskRead("main") || r.AskRead("nobody") || !r.AskRead("alpha") {
		t.Fatal("only alpha is read by a runner")
	}
	meter := r.meterFolders("n1", b, boards)
	if got := r.readNow(b, boards, meter); !slices.Equal(got, []string{"a"}) {
		t.Fatalf("asked %v", got)
	}
	if got := r.readNow(b, boards, meter); len(got) != 0 {
		t.Fatalf("asked again %v", got)
	}
	now = now.Add(2 * OfflineAfter)
	if r.AskRead("alpha") {
		t.Fatal("its machine is offline")
	}
}
