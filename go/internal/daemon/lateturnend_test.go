package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/runs"
)

func shotHolds(pools []leases.Pool) int {
	for _, pool := range pools {
		if pool.Kind == "mac:shots" {
			return len(pool.Held)
		}
	}
	return 0
}

func TestLateTurnEndKeepsTheNewTurnResources(t *testing.T) {
	for _, kind := range []string{"Stop", "StopFailure", "SessionEnd", "inferred failure"} {
		t.Run(kind, func(t *testing.T) {
			const wired, hold = true, true
			d, _ := tellDaemon(t, wired)
			agent := teamtest.Key(t, d.cfg.Home, "alice")
			if _, err := d.db.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(91, 'shop', '', 1)"); err != nil {
				t.Fatal(err)
			}
			if err := db.SetCarry(d.db, db.Carry{Workspace: 91, Agent: agent}, 1); err != nil {
				t.Fatal(err)
			}
			if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: agent}); err != nil {
				t.Fatal(err)
			}
			d.runs.Changed()
			if _, err := d.leases.Take(nil, "mac:shots", agent, hold, 0, time.Minute); err != nil {
				t.Fatal(err)
			}
			asks := 0
			control := d.screenEnv()
			control.Ask = func(context.Context, string, string, screen.Ask) (screen.Answer, bool, error) {
				asks++
				return screen.Answer{Allow: true}, true, nil
			}
			window := screen.Window{ID: 7, App: "Finder", Bundle: "com.apple.finder", PID: 100}
			allow := func() {
				t.Helper()
				if err := control.AllowControl(context.Background(), agent, "ask", "click", window); err != nil {
					t.Fatal(err)
				}
			}
			allow()
			if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
				(1,?,'session_prepared','{"launch":"L"}'),
				(10,?,'UserPromptSubmit','{"handline_launch":"L","session_id":"s","turn_id":"one","hook_us":100}'),
				(10,?,'UserPromptSubmit','{"handline_launch":"L","session_id":"s","turn_id":"two","hook_us":300}')`, agent, agent, agent); err != nil {
				t.Fatal(err)
			}
			end := db.TurnEnd{Kind: kind, Launch: "L", Session: "s", TurnID: "one", At: 10, HookUS: 200}
			if kind == "inferred failure" {
				end.Kind, end.Inferred, end.HookUS = "StopFailure", true, 0
			}
			d.hooks.TurnEnded(agent, end)
			allow()
			if asks != 1 {
				t.Fatalf("late end released control: asks=%d", asks)
			}
			if _, ok, err := db.CarryOf(d.db, agent); err != nil || !ok {
				t.Fatalf("late end released carry: %v", err)
			}
			if held := d.leases.View(); shotHolds(held) != 1 {
				t.Fatalf("late end released lease: %+v", held)
			}
			end.Kind, end.Inferred, end.At, end.HookUS = "Stop", false, 11, 400
			d.hooks.TurnEnded(agent, end)
			allow()
			if asks != 2 {
				t.Fatalf("current end did not release control: asks=%d", asks)
			}
			if _, ok, err := db.CarryOf(d.db, agent); err != nil || ok {
				t.Fatalf("current end did not release carry: %v", err)
			}
			if held := d.leases.View(); shotHolds(held) != 0 {
				t.Fatalf("current end did not release lease: %+v", held)
			}
		})
	}
}

func TestReplayedStopCannotReleaseANewerTurn(t *testing.T) {
	const hold = true
	d := start(t, fakeAuth{key: "k"}, "")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: "a"}); err != nil {
		t.Fatal(err)
	}
	d.runs.Changed()
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{"launch":"L"}')`); err != nil {
		t.Fatal(err)
	}
	stop := map[string]any{"agent": "a", "kind": "Stop", "at": json.Number("10"), "request_id": "same-stop",
		"data": map[string]any{"handline_launch": "L", "hook_us": json.Number("100")}}
	if _, err := d.hooks.Record(&rpc.Conn{}, stop); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','UserPromptSubmit','{"handline_launch":"L","hook_us":200}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.leases.Take(nil, "mac:shots", "a", hold, 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	if err := hooks.AppendSpool(d.cfg.Home, "a", "Stop", stop["data"].(map[string]any), "same-stop", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := d.hooks.Ingest(); err != nil {
		t.Fatal(err)
	}
	if held := d.leases.View(); shotHolds(held) != 1 {
		t.Fatalf("replayed stop released lease: %+v", held)
	}
}

func TestAccountTurnEndRechecksAfterANewerPrompt(t *testing.T) {
	d := start(t, fakeAuth{key: "k"}, "")
	model := "model"
	if _, err := team.NewRoster(d.cfg.Home).Register("team/a", team.RegisterOpts{Model: &model}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload,account) VALUES
		(1,'a','session_prepared','{"launch":"L"}',''),
		(10,'a','StopFailure','{"handline_launch":"L","error":"rate_limit","error_code":"credits_required"}','account')`); err != nil {
		t.Fatal(err)
	}
	end := db.TurnEnd{Kind: "StopFailure", Launch: "L", At: 10, HookUS: 100}
	if current, err := db.EndsCurrentTurn(d.db, "a", end); err != nil || !current {
		t.Fatalf("initial check: current=%v error=%v", current, err)
	}
	if _, err := d.db.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','UserPromptSubmit','{"handline_launch":"L","hook_us":200}')`); err != nil {
		t.Fatal(err)
	}
	if err := d.accountTurnEnded("a", end); err != nil {
		t.Fatal(err)
	}
	if got := refusedBy(t, d.db, model); len(got) != 0 {
		t.Fatalf("late failure refused account: %v", got)
	}
}
