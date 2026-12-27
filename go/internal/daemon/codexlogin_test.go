package daemon

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/compose"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// Kim's Codex login on the machine of the workspace, another person's: the runner's heartbeat names its folder, which holds no email,
// the master knows it as her account, also once it started again, and her seat there no longer waits for a login.
func TestACodexLoginOnARunnerEndsItsSeatsWait(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("testdata", "codexlogin"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.Accounts = nil })

	mhome := master.cfg.Home
	teamtest.Set(t, mhome, "bob", "vendor", "codex")
	bob := teamtest.Key(t, mhome, "bob")
	storetest.Exec(t, master.db, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	storetest.Exec(t, master.db, "UPDATE workspaces SET machine = ? WHERE id = (SELECT workspace FROM agents WHERE 'a' || id = ?)", node, bob)
	seat, err := team.SeatFor(master.db, bob, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (team.Accounts{Home: mhome, Owner: "p2"}).Add("cx", "codex"); err != nil {
		t.Fatal(err)
	}
	cfg := compose.Config{DB: master.db, Home: mhome, Nodes: master.nodes, Log: t.Logf}
	env := &supervisor.Env{DB: master.db, Home: mhome, Log: t.Logf}
	t.Cleanup(env.Wait)
	seats := compose.New(cfg).Lifecycle(cfg, compose.LifecycleConfig{Env: env}).Launch
	if why, login := seats.LoginStatus(seat, lifecycle.LoginTarget{Machine: node}, hold.Reason{}); why != "no_account" || login == nil || login.Vendor != "codex" || !slices.Equal(login.Accounts, []string{"cx"}) {
		t.Fatalf("before the login the seat waits for %q, %+v", why, login)
	}

	rel := codexLogin(t, master, r, node, home, "cx")
	want := map[string]string{"cx": filepath.Join(mhome, rel)}
	if got := master.nodes.Accounts(node); !maps.Equal(got, want) {
		t.Fatalf("the runner's accounts are %v, want %v", got, want)
	}
	if why, login := seats.LoginStatus(seat, lifecycle.LoginTarget{Machine: node}, hold.Reason{}); why != "" || login != nil {
		t.Fatalf("after the login the seat waits for %q, %+v", why, login)
	}

	beat, at, _ := master.nodes.Heard(node)
	again := nodes.New(master.db, mhome) // the master started again: it knows the login from its board
	again.AccountFor = team.Accounts{Home: mhome}.OfMachine
	again.Hear(node, beat, at)
	if got := again.Accounts(node); !maps.Equal(got, want) {
		t.Fatalf("after a restart the runner's accounts are %v, want %v", got, want)
	}

	// Kim's account goes and another takes its name: her login, still in the folder there, is never its, not while its own login waits
	// nor once that is cancelled.
	storetest.Exec(t, master.db, "DELETE FROM accounts WHERE name = 'cx'")
	if _, err := (team.Accounts{Home: mhome}).Add("cx", "codex"); err != nil {
		t.Fatal(err)
	}
	none := func(when string) {
		t.Helper()
		if err := r.SendBeat(); err != nil {
			t.Fatal(err)
		}
		if got := master.nodes.Accounts(node); len(got) != 0 {
			t.Fatalf("%s: the runner's accounts are %v", when, got)
		}
	}
	none("added under the name")
	l, err := nodes.Logins{R: master.nodes}.Start(node, "cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	none("its login waits")
	if err := (nodes.Logins{R: master.nodes}).Cancel(node, l.ID); err != nil {
		t.Fatal(err)
	}
	none("its login cancelled")
}

// codexLogin logs acct in on the runner r of home from the master, and answers its config dir in home once a heartbeat named it.
func codexLogin(t *testing.T, master *Daemon, r *runner.Runner, node, home, acct string) (rel string) {
	t.Helper()
	l, err := nodes.Logins{R: master.nodes}.Start(node, acct, "codex")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := team.LoginFolder(master.db, node, acct)
	if err != nil || folder == "" {
		t.Fatalf("its folder there: %q, %v", folder, err)
	}
	rel = filepath.Join("accounts", paths.Unregistered, folder, ".codex")
	if err := os.WriteFile(filepath.Join(home, rel, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(hangWait); ; time.Sleep(20 * time.Millisecond) {
		got, err := nodes.Logins{R: master.nodes}.State(node, l.ID)
		if err != nil || time.Now().After(end) {
			t.Fatalf("the login: %+v, %v", got, err)
		}
		if got.State == weblogin.Done {
			break
		}
	}
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	return rel
}

// Removing an account logs it out on the runner it is logged in on: at once when the runner is up, else at a heartbeat of it.
func TestARemovedAccountIsLoggedOutOnItsRunner(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("testdata", "codexlogin"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.Accounts = nil })
	accts := team.Accounts{Home: master.cfg.Home}
	login := func(acct string) (folder string) {
		t.Helper()
		if _, err := accts.Add(acct, "codex"); err != nil {
			t.Fatal(err)
		}
		return filepath.Dir(filepath.Join(home, codexLogin(t, master, r, node, home, acct)))
	}
	gone := func(folder string) {
		t.Helper()
		for end := time.Now().Add(hangWait); ; time.Sleep(20 * time.Millisecond) {
			_, err := os.Stat(folder)
			left, lerr := team.LogoutsLeft(master.db, node)
			if os.IsNotExist(err) && lerr == nil && len(left) == 0 {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("its folder there: %v; still to be logged out: %v, %v", err, left, lerr)
			}
		}
	}

	away := login("away")
	there, err := nodes.Logins{R: master.nodes}.Of("away")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accts.Remove(master.db, "away", team.RunLogout, there); err != nil { // as when the runner was offline: nothing asked of it
		t.Fatal(err)
	}
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	gone(away)

	// A login begun in a folder with one left in it logs that out first.
	again := login("again")
	storetest.Exec(t, master.db, "INSERT INTO cursors(name, row_id, updated) VALUES(?, 1, 0)", "runner_logout:"+node+"/"+filepath.Base(again))
	l, err := nodes.Logins{R: master.nodes}.Start(node, "again", "codex")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(again, ".codex", "auth.json")); !os.IsNotExist(err) {
		t.Fatalf("the login left there is still in the folder: %v", err)
	}

	up := login("up")
	app := helloAs(t, master, mustPair(t, master))
	remove := func(acct string) {
		t.Helper()
		if res := rpcAs(app, "account.remove", `{"account":"`+acct+`","confirm":"`+acct+`","request_id":"rm-`+acct+`"}`); res["result"] == nil {
			t.Fatalf("%v", res)
		}
	}
	remove("up")
	gone(up)
	remove("again") // its login still waits: it ends with the account
	gone(again)
	if got, err := (nodes.Logins{R: master.nodes}).State(node, l.ID); err != nil || got.State != weblogin.Cancelled {
		t.Fatalf("the login of a removed account: %+v, %v", got, err)
	}
}
