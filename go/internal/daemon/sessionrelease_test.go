package daemon

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/runs"
)

type sessionGate struct{ granted func() }

func (sessionGate) Current(agent string) int64 {
	if agent == "b" {
		return 2
	}
	return 0
}
func (sessionGate) Open(agent string, task int64) bool        { return agent == "b" && task == 2 }
func (sessionGate) Wait(string, int64, string) (int64, error) { return 1, nil }
func (gate sessionGate) Granted(int64, string)                { gate.granted() }
func (sessionGate) Dropped(int64, string)                     {}
func (sessionGate) CloseStray(map[int64]bool)                 {}

func waitingSessionLease(t *testing.T, base *Daemon, grant func()) *Daemon {
	t.Helper()
	const hold = true
	if err := runs.Set(base.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: "a"}); err != nil {
		t.Fatal(err)
	}
	base.runs.Changed()
	d := &Daemon{cfg: base.cfg, db: base.db, screens: base.screens, webtabs: base.webtabs}
	d.screenOnce.Do(func() { d.screenControl = base.screenEnv() })
	d.leases = &leases.Manager{Shared: base.runs.Shared, Named: base.runs.Named, Tasks: sessionGate{granted: grant}}
	if _, err := d.leases.Take(nil, "mac:shots", "a", hold, 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := d.leases.Take(nil, "mac:shots", "b", hold, 0, time.Minute); err == nil {
		t.Fatal("second agent did not wait")
	}
	return d
}

func TestHookTellsAfterReleasingTheSessionLock(t *testing.T) {
	base := start(t, fakeAuth{key: "k"}, "")
	var d *Daemon
	told := make(chan struct{})
	d = waitingSessionLease(t, base, func() { lock := d.sessionReleaseLock("a"); lock.Lock(); close(told); lock.Unlock() })
	done := make(chan struct{})
	go func() { d.turnEnded("a", db.TurnEnd{Kind: "SessionEnd"}); close(done) }()
	select {
	case <-done:
		select {
		case <-told:
		default:
			t.Fatal("the grant was not told")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the tell waited on the session lock")
	}
}

func TestPreparedLaunchDoesNotWaitForLeaseTelling(t *testing.T) {
	base := start(t, fakeAuth{key: "k"}, "")
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	d := waitingSessionLease(t, base, func() { close(entered); <-release })
	go func() { d.releasePreparedSession("a"); close(done) }()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the grant was not told")
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the launch waited for the tell")
	}
	second := make(chan struct{})
	go func() { d.releasePreparedSession("a"); close(second) }()
	select {
	case <-second:
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("the second launch waited for the tell")
	}
	close(release)
	d.wg.Wait()
}

func TestReplacedSessionHooksLeaveNewLeases(t *testing.T) {
	const hold, command = true, false
	for _, kind := range []string{"Stop", "StopFailure", "SessionEnd"} {
		t.Run(kind, func(t *testing.T) {
			d := start(t, fakeAuth{key: "k"}, "")
			if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 2, SetBy: "a"}); err != nil {
				t.Fatal(err)
			}
			d.runs.Changed()
			control := d.screenEnv()
			asks := 0
			control.Ask = func(context.Context, string, string, screen.Ask) (screen.Answer, bool, error) {
				asks++
				return screen.Answer{Allow: true}, true, nil
			}
			window := screen.Window{ID: 7, App: "Finder", Bundle: "com.apple.finder", PID: 100}
			allow := func() {
				t.Helper()
				if err := control.AllowControl(context.Background(), "a", "ask", "click", window); err != nil {
					t.Fatal(err)
				}
			}
			allow()
			if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{"launch":"old"}')`); err != nil {
				t.Fatal(err)
			}
			for _, holding := range []bool{hold, command} {
				if _, err := d.leases.Take(nil, "mac:shots", "a", holding, os.Getpid(), time.Minute); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(2,'a','session_prepared','{"launch":"new"}')`); err != nil {
				t.Fatal(err)
			}
			d.nodes.Prepared("a", "new")
			allow()
			if asks != 2 {
				t.Fatalf("old control was not released: %d asks", asks)
			}
			for _, pool := range d.leases.View() {
				if pool.Kind == "mac:shots" && len(pool.Held) != 0 {
					t.Fatalf("old lease remains: %+v", pool.Held)
				}
			}
			for _, holding := range []bool{hold, command} {
				if _, err := d.leases.Take(nil, "mac:shots", "a", holding, os.Getpid(), time.Minute); err != nil {
					t.Fatal(err)
				}
			}
			d.hooks.TurnEnded("a", db.TurnEnd{Kind: kind, Launch: "old"})
			allow()
			if asks != 2 {
				t.Fatalf("new control was released: %d asks", asks)
			}
			for _, pool := range d.leases.View() {
				if pool.Kind == "mac:shots" && len(pool.Held) == 2 {
					return
				}
			}
			t.Fatal("new lease was released")
		})
	}
}

func TestLateFailureCannotRefuseTheCurrentLaunch(t *testing.T) {
	d := start(t, fakeAuth{key: "k"}, "")
	model := "model"
	if _, err := team.NewRoster(d.cfg.Home).Register("team/a", team.RegisterOpts{Model: &model}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload,account) VALUES
		(1,'a','session_prepared','{"launch":"new"}',''),
		(2,'a','StopFailure','{"handline_launch":"old","error":"rate_limit","error_code":"credits_required"}','account')`); err != nil {
		t.Fatal(err)
	}
	if err := d.accountTurnEnded("a", db.TurnEnd{Kind: "StopFailure", Launch: "new"}); err != nil {
		t.Fatal(err)
	}
	if got := refusedBy(t, d.db, model); len(got) != 0 {
		t.Fatalf("late failure refused an account: %v", got)
	}
}

func TestCurrentFailureRefusesItsAccount(t *testing.T) {
	d := start(t, fakeAuth{key: "k"}, "")
	model := "model"
	if _, err := team.NewRoster(d.cfg.Home).Register("team/a", team.RegisterOpts{Model: &model}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload,account) VALUES
		(1,'a','session_prepared','{"launch":"current"}',''),
		(2,'a','StopFailure','{"handline_launch":"current","error":"rate_limit","error_code":"credits_required"}','account')`); err != nil {
		t.Fatal(err)
	}
	if err := d.accountTurnEnded("a", db.TurnEnd{Kind: "StopFailure", Launch: "current"}); err != nil {
		t.Fatal(err)
	}
	if got := refusedBy(t, d.db, model); !got["account"] {
		t.Fatalf("current failure not recorded: %v", got)
	}
}

func TestCurrentSessionEndReleasesItsLease(t *testing.T) {
	const hold = true
	d := start(t, fakeAuth{key: "k"}, "")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: "a"}); err != nil {
		t.Fatal(err)
	}
	d.runs.Changed()
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{"launch":"current"}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.leases.Take(nil, "mac:shots", "a", hold, 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	d.hooks.TurnEnded("a", db.TurnEnd{Kind: "SessionEnd", Launch: "current"})
	for _, pool := range d.leases.View() {
		if pool.Kind == "mac:shots" && len(pool.Held) != 0 {
			t.Fatalf("lease remains: %+v", pool.Held)
		}
	}
}

func TestLateSessionEndAfterDaemonRestartKeepsTheNewLease(t *testing.T) {
	const hold = true
	d := start(t, fakeAuth{key: "k"}, "")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{"launch":"new"}')`); err != nil {
		t.Fatal(err)
	}
	config := d.cfg
	d.Close()
	restarted, err := Start(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restarted.Close)
	if _, err := restarted.leases.Take(nil, "mac:shots", "a", hold, 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	restarted.hooks.TurnEnded("a", db.TurnEnd{Kind: "SessionEnd", Launch: "old"})
	for _, pool := range restarted.leases.View() {
		if pool.Kind == "mac:shots" && len(pool.Held) == 1 {
			return
		}
	}
	t.Fatal("old session released the lease after restart")
}

func TestOldStopDoesNotEndTheNewLaunchCarry(t *testing.T) {
	const wired = true
	d, _ := tellDaemon(t, wired)
	agent := teamtest.Key(t, d.cfg.Home, "alice")
	if _, err := d.db.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'shop', '', 1)"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCarry(d.db, db.Carry{Workspace: 91, Agent: agent}, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,?,'session_prepared','{"launch":"new"}')`, agent); err != nil {
		t.Fatal(err)
	}
	d.hooks.TurnEnded(agent, db.TurnEnd{Kind: "Stop", Launch: "old"})
	if _, ok, err := db.CarryOf(d.db, agent); err != nil || !ok {
		t.Fatalf("old stop ended the carry: %v", err)
	}
	d.hooks.TurnEnded(agent, db.TurnEnd{Kind: "Stop", Launch: "new"})
	if _, ok, err := db.CarryOf(d.db, agent); err != nil || ok {
		t.Fatalf("current stop left the carry: %v", err)
	}
}

func TestCurrentStopReleasesOnlyHolds(t *testing.T) {
	const hold, command = true, false
	d := start(t, fakeAuth{key: "k"}, "")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 2, SetBy: "a"}); err != nil {
		t.Fatal(err)
	}
	d.runs.Changed()
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{"launch":"current"}')`); err != nil {
		t.Fatal(err)
	}
	for _, holding := range []bool{hold, command} {
		if _, err := d.leases.Take(nil, "mac:shots", "a", holding, os.Getpid(), time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	d.hooks.TurnEnded("a", db.TurnEnd{Kind: "Stop", Launch: "current"})
	for _, pool := range d.leases.View() {
		if pool.Kind == "mac:shots" && len(pool.Held) == 1 && !pool.Held[0].Hold {
			return
		}
	}
	t.Fatal("the command lease did not survive the stop")
}

func TestPreparedLaunchWaitsForEarlierRelease(t *testing.T) {
	d := start(t, fakeAuth{key: "k"}, "")
	lock := d.sessionReleaseLock("a")
	lock.Lock()
	started, done := make(chan struct{}), make(chan struct{})
	go func() {
		close(started)
		d.releasePreparedSession("a")
		close(done)
	}()
	<-started
	select {
	case <-done:
		lock.Unlock()
		t.Fatal("launch passed the earlier release")
	default:
	}
	lock.Unlock()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("launch did not finish")
	}
}
