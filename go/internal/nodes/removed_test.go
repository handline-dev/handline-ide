package nodes

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	_ "github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// removal is a board whose owner's runner n1 is up, with the accounts as the daemon keeps them.
func removal(t *testing.T) (r *Registry, add func(name, vendor string), remove func(name string)) {
	t.Helper()
	home := t.TempDir()
	d := teamtest.DB(t, home)
	storetest.Exec(t, d, "INSERT INTO nodes(id, joined_at, working, person) VALUES('n1', 1, 1, 1)")
	r = New(d, home)
	r.AccountFor = team.Accounts{Home: home}.OfMachine
	add = func(name, vendor string) {
		t.Helper()
		if _, err := (team.Accounts{Home: home, Owner: "p1"}).Add(name, vendor); err != nil {
			t.Fatal(err)
		}
	}
	remove = func(name string) {
		t.Helper()
		there, err := Logins{R: r}.Of(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := (team.Accounts{Home: home}).Remove(d, name, func([]string, map[string]string) int { return 0 }, there); err != nil {
			t.Fatal(err)
		}
	}
	return r, add, remove
}

// An account removed and another added under its name: the login the first left on a runner is never the second's, with no heartbeat in
// between, with the next one, nor once the master started again; and it is kept to be logged out there.
func TestALoginLeftByARemovedAccountIsNeverItsNamesakes(t *testing.T) {
	for _, vendor := range []string{"claude", "codex"} {
		t.Run(vendor, func(t *testing.T) {
			r, add, remove := removal(t)
			add("kims", vendor)
			a := runner.BeatAccount{Name: "kims", Email: "kim@example.com", MasterLogin: true, Dir: "accounts/.unregistered/kims/.claude"}
			if vendor == "codex" {
				folder, err := team.NewLoginFolder(r.DB, "n1", "kims")
				if err != nil {
					t.Fatal(err)
				}
				a = runner.BeatAccount{Name: folder, Vendor: vendor, MasterLogin: true, Dir: "accounts/.unregistered/" + folder + "/.codex"}
			}
			r.logins["n1/"+a.Name] = true // as Start leaves it
			beat := runner.Beat{Accounts: []runner.BeatAccount{a}}
			r.Hear("n1", beat, time.Now())
			if got, want := r.Accounts("n1"), map[string]string{"kims": filepath.Join(r.Home, a.Dir)}; !maps.Equal(got, want) {
				t.Fatalf("before: %v, want %v", got, want)
			}
			none := func(when string, r *Registry) {
				t.Helper()
				board, named := r.accountHere("n1", a.Name)
				if got, in := r.Accounts("n1"), r.LoggedIn(); len(got) != 0 || len(in) != 0 || board != "" || !named {
					t.Fatalf("%s: logged in %v, %v; its usage counts under %q, %v", when, got, in, board, named)
				}
				if got := paths.ListAccounts(r.Home); len(got) > 1 {
					t.Fatalf("%s: the accounts are %v", when, got)
				}
			}
			remove("kims")
			none("removed", r)
			add("kims", vendor)
			none("added again", r)
			r.Hear("n1", beat, time.Now())
			none("heard again", r)
			again := New(r.DB, r.Home)
			again.AccountFor = r.AccountFor
			again.Hear("n1", beat, time.Now())
			none("the master started again", again)
			if left, err := team.LogoutsLeft(r.DB, "n1"); err != nil || !slices.Equal(left, []string{a.Name}) {
				t.Fatalf("to be logged out: %v, %v", left, err)
			}
		})
	}
}

// A login the runner kept, its machine's own, makes no account anew at the next heartbeat; the account of its email, added again, has it.
// A login begun there for the new account is the new account's.
func TestAMachinesOwnLoginOfARemovedAccount(t *testing.T) {
	r, add, remove := removal(t)
	hear := func(email string) {
		r.Hear("n1", runner.Beat{Accounts: []runner.BeatAccount{{Name: "kims", Email: email, MasterLogin: true, Dir: "accounts/kims/.claude"}}}, time.Now())
	}
	on := func(when, want string) {
		t.Helper()
		if board, _ := r.accountHere("n1", "kims"); board != want {
			t.Fatalf("%s: the folder is %q, want %q", when, board, want)
		}
	}
	left := func() {
		t.Helper()
		if err := team.LoggedOutThere(r.DB, "n1", "kims"); err != nil {
			t.Fatal(err)
		}
	}
	hear("kim@example.com")
	on("first", "kims")
	remove("kims")
	left()
	hear("kim@example.com")
	on("heard again", "")
	if got := paths.ListAccounts(r.Home); len(got) != 0 {
		t.Fatalf("an account was made anew: %v", got)
	}
	add("kims", "claude")
	r.logins["n1/kims"] = true
	hear("kim@example.com")
	on("its login waits", "")
	r.Hear("n1", runner.Beat{}, time.Now())
	hear("kim@example.com")
	on("logged in for the new account", "kims")
	remove("kims")
	if got, err := (team.Accounts{Home: r.Home, Owner: "p1"}).ByEmail("kim@example.com", "work"); err != nil || got != "work" {
		t.Fatalf("%q, %v", got, err)
	}
	hear("kim@example.com")
	on("its email is another account's", "work")
	if left, err := team.LogoutsLeft(r.DB, "n1"); err != nil || len(left) != 0 {
		t.Fatalf("to be logged out: %v, %v", left, err)
	}
	add("kims", "claude") // its login there was signed in with work's email
	if there, err := (Logins{R: r}).Of("kims"); err != nil || len(there) != 0 {
		t.Fatalf("another account's login is logged out: %v, %v", there, err)
	}
}

// A runner not heard from since the master started may hold the account in the folder of its name, which is kept to be logged out.
func TestARunnerNotHeardFromIsKeptToLogOut(t *testing.T) {
	r, add, remove := removal(t)
	add("kims", "claude")
	remove("kims")
	if left, err := team.LogoutsLeft(r.DB, "n1"); err != nil || !slices.Equal(left, []string{"kims"}) {
		t.Fatalf("to be logged out: %v, %v", left, err)
	}
	r.Hear("n1", runner.Beat{}, time.Now())
	add("kims", "claude")
	if there, err := (Logins{R: r}).Of("kims"); err != nil || len(there) != 0 {
		t.Fatalf("heard, and naming no folder of it: %v, %v", there, err)
	}
}
