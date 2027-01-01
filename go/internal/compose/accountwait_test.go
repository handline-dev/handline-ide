package compose

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/hold"
)

// atPct writes acct's status at pct of its 5h window, as a session's statusline leaves it.
func atPct(t *testing.T, home, acct string, pct int) {
	t.Helper()
	now := time.Now().Unix()
	win := func(minutes, pct int) map[string]any {
		return map[string]any{"minutes": minutes, "used_percent": pct, "resets_at": now + 3600, "observed_at": now, "carried": false, "lost": false}
	}
	b, _ := json.Marshal(map[string]any{"collected_at": now, "windows": []any{win(300, pct), win(10080, 10)}})
	if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, home, acct), "status.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// A closed agent's wait on its own account, read through the daemon's launcher: AccountWait's word, and the cause a task waiting on the
// agent is filed under (Task.waiting.on).
func TestAWaitOnAClosedAgentIsFiledUnderCapWhenItsAccountIsPausedAndWallAtItsLimit(t *testing.T) {
	p, lc, env, _ := wired(t)
	alice := teamtest.Key(t, p.home, "alice")
	d, home := p.db, p.home
	_, _ = d.Exec("UPDATE board_requests SET state = 'closed'") // wired's begin, ahead of the task
	sessiontest.Close(d, alice, "s-alice")
	dbpkg.SetAccount(d, alice, "a1", "")
	dbpkg.SetCursor(d, "clear_owed:"+alice, 5) // the task waits on alice itself
	tid, err := dbpkg.NewTask(d, "fix it", alice, "p1", 0, dbpkg.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	dbpkg.SetTaskQueued(d, tid, "p1")
	rid, _ := dbpkg.AddRequest(d, dbpkg.NewRequest{Requester: "p1", Target: alice, Body: "fix it", Kind: "task"})
	dbpkg.LinkRequest(d, tid, rid)
	check := func(wait, on string) {
		t.Helper()
		if w, err := (lifecycleStarter{m: lc.Manager}).AccountWait(d, alice); err != nil || w != wait {
			t.Fatalf("AccountWait %q %v, want %q", w, err, wait)
		}
		if err := env.SweepHolds(time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
		raw, _, _ := dbpkg.Meta(d, fmt.Sprintf("taskhold:%d", tid))
		var rec struct{ On string }
		if json.Unmarshal([]byte(raw), &rec); rec.On != on {
			t.Fatalf("filed under %q, want %q: %s", rec.On, on, raw)
		}
	}
	atPct(t, home, "a1", 10)
	check("", "owner")
	if _, err := d.Exec("UPDATE accounts SET paused = 1 WHERE name = 'a1'"); err != nil {
		t.Fatal(err)
	}
	check("full", "full") // nothing starts on a paused account
	d.Exec("UPDATE accounts SET paused = 0 WHERE name = 'a1'")
	atPct(t, home, "a1", 100)
	check("wall", "wall")
	// Once the task is given to it, its live cause remains available without creating a task hold.
	const taskCurrent = true
	if err := dbpkg.SetCurrentTask(d, alice, tid, taskCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := dbpkg.AddEvent(d, alice, "task_begin", dbpkg.KV{K: "task_id", V: tid}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid); err != nil {
		t.Fatal(err)
	}
	until := time.Now().Unix() + 3600
	if err := sessiontest.Park(d, alice, states.Parked, until, "wall", ""); err != nil {
		t.Fatal(err)
	}
	if err := dbpkg.SetSwitch(d, dbpkg.AccountSwitch{Agent: alice, Cause: "usage", From: "a1", Phase: dbpkg.SwitchWaiting, Since: 1}); err != nil {
		t.Fatal(err)
	}
	if err := env.SweepHolds(time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	if raw, _, _ := dbpkg.Meta(d, fmt.Sprintf("taskhold:%d", tid)); raw != "" {
		t.Fatalf("begun task got a hold: %s", raw)
	}
	if cause := env.LiveHold(alice).WaitCause(); cause == nil || cause.Kind != hold.UsageWall || cause.Account != "a1" || cause.Until == "" {
		t.Fatalf("cause %+v", cause)
	}
}
