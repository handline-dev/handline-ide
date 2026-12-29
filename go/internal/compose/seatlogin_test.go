package compose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// A member's seat waits for an account while the one they added is not logged in, a cancelled login included, and its stored view says it
// can start as the login lands, with no tick.
func TestASeatsViewFollowsItsPersonsLogin(t *testing.T) {
	p, _, _ := termTickRig(t)
	p.Tick(cfgOf(p), TickConfig{Terminals: true}) // builds the view; the loop is never started
	if _, err := p.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	seat, err := team.SeatFor(p.db, teamtest.Key(t, p.home, "bob"), "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	says := func(when, want string) { t.Helper(); seatSays(t, p, seat, when, want) }
	p.RefreshView(seat)
	says("none added", `["no_account", {"machine": "", "vendor": "claude", "accounts": []}]`)

	if _, err := (team.Accounts{Home: p.home, Owner: "p2"}).Add("kims", "claude"); err != nil {
		t.Fatal(err)
	}
	follow := func(account string) { p.RefreshSeatsOn(account); p.seats.Wait() }
	follow("kims")
	const waiting = `["no_account", {"machine": "", "vendor": "claude", "accounts": ["kims"]}]`
	says("added", waiting)

	claude := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\necho https://claude.example/authorize?x=1\nread code\ntouch \"$CLAUDE_CONFIG_DIR/.credentials.json\"\n"
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ended := make(chan string, 4)
	logins := &weblogin.Manager{Home: p.home, Lookup: func(string) (string, error) { return claude, nil }}
	logins.Changed = func(account string, l weblogin.Login) {
		follow(account)
		if l.State != weblogin.Waiting && l.State != weblogin.CodeSent {
			ended <- l.State
		}
	}
	t.Cleanup(logins.Close)
	login := func(finish func(id string) error, want string) {
		t.Helper()
		l, err := logins.Start("kims")
		if err != nil {
			t.Fatal(err)
		}
		if err := finish(l.ID); err != nil {
			t.Fatal(err)
		}
		select {
		case got := <-ended:
			if got != want {
				t.Fatalf("the login ended %s, want %s", got, want)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("the login did not end")
		}
	}
	login(logins.Cancel, weblogin.Cancelled)
	says("login cancelled", waiting)
	login(func(id string) error { return logins.SendCode(id, "abc") }, weblogin.Done)
	says("login landed", `[null, null]`)
}

// A member's seat on a runner that is up waits for an account until a heartbeat names theirs logged in there, not for the machine.
func TestASeatOnARunnerWaitsForALoginThere(t *testing.T) {
	p, home, reg := runnerLoginRig(t)
	bob := teamtest.Key(t, home, "bob")
	for _, q := range []storetest.Stmt{
		storetest.Q("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"),
		storetest.Q("INSERT INTO nodes(id, joined_at, working) VALUES('m0', 1, 1), ('r1', 2, 1)"),
		storetest.Q("UPDATE workspaces SET machine = 'r1' WHERE id = (SELECT workspace FROM agents WHERE 'a' || id = ?)", bob)} {
		if _, err := p.db.Exec(string(q.Text), q.Args...); err != nil {
			t.Fatal(err)
		}
	}
	seat, err := team.SeatFor(p.db, bob, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (team.Accounts{Home: home, Owner: "p2"}).Add("kims", "claude"); err != nil {
		t.Fatal(err)
	}
	env := &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}
	t.Cleanup(env.Wait)
	env.Ports = p.SupervisorPorts(p.Lifecycle(cfgOf(p), LifecycleConfig{Env: env}))
	p.Bind(p.db, env)
	p.Tick(cfgOf(p), TickConfig{Terminals: true})
	hear := func(accounts ...runner.BeatAccount) {
		reg.Hear("r1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"claude"}}, Accounts: accounts}, time.Now())
		p.RefreshSeatsOn("kims")
		p.seats.Wait()
	}
	p.RefreshView(seat)
	seatSays(t, p, seat, "the runner not heard from", `["machine_off", null]`)
	p.RefreshView(bob)
	seatSays(t, p, bob, "the owner's agent on the offline runner", `["machine_off", null]`)
	hear()
	seatSays(t, p, seat, "not logged in there", `["no_account", {"machine": "r1", "vendor": "claude", "accounts": ["kims"]}]`)
	hear(runner.BeatAccount{Name: "kims", Email: "kim@example.com", Dir: "accounts/kims/.claude"})
	seatSays(t, p, seat, "logged in there", `[null, null]`)
	if _, err := p.db.Exec("UPDATE nodes SET working = 0 WHERE id = 'r1'"); err != nil {
		t.Fatal(err)
	}
	p.RefreshView(bob)
	seatSays(t, p, bob, "the owner's agent on a device set to Off", `["machine_off", null]`)
}

// seatSays fails unless seat's stored view has want as its seat_wait and needs_login.
func seatSays(t *testing.T, p *Parts, seat, when, want string) {
	t.Helper()
	var raw string
	if err := p.db.QueryRow("SELECT json_array(json_extract(view, '$.seat_wait'), json_extract(view, '$.needs_login')) FROM agent_view WHERE agent = ?", seat).Scan(&raw); err != nil {
		t.Fatalf("%s: %v", when, err)
	}
	var got, wanted any
	if json.Unmarshal([]byte(raw), &got) != nil || json.Unmarshal([]byte(want), &wanted) != nil {
		t.Fatalf("%s: %s", when, raw)
	}
	if !reflect.DeepEqual(got, wanted) {
		t.Fatalf("%s: seat_wait and needs_login are %v, want %v", when, got, wanted)
	}
}

func runnerLoginRig(t *testing.T) (*Parts, string, *nodes.Registry) {
	t.Helper()
	var reg *nodes.Registry
	p, home := rigWith(t, func(c *Config) {
		reg = nodes.New(c.DB, c.Home)
		reg.Self, reg.Version = "m0", "v1"
		reg.Placer = &placement.Placer{DB: c.DB, Reg: reg}
		c.Nodes = reg
	})
	return p, home, reg
}

// A login that moves asks the tick loop for a reconcile sweep at once, so an agent stalled on that login is lifted without waiting for
// the next tick; asking twice is one sweep.
func TestAMovedLoginAsksForASweepBetweenTicks(t *testing.T) {
	p, _, _ := termTickRig(t)
	p.RefreshSeatsOn("main")
	p.seats.Wait()
	select {
	case <-p.wake:
	default:
		t.Fatal("no sweep was asked for")
	}
	p.WakeSweep()
	p.WakeSweep()
	<-p.wake
	select {
	case <-p.wake:
		t.Fatal("two asks made two sweeps")
	default:
	}
}
