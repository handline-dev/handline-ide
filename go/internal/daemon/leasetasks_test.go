package daemon

import (
	"errors"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/runs"
)

// The daemon's leases wait on its task board: with This Mac's one turn at a shared run held, a2's ask blocks its current task on a
// gate, and the turn coming free reserves it for that task, closes the gate and lets a2 take it.
func TestALeaseAskWaitsAsAGateOnTheAgentsTask(t *testing.T) {
	t.Parallel()
	d := start(t, fakeAuth{key: "k"}, "")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: "a1"}); err != nil {
		t.Fatal(err)
	}
	d.runs.Changed() // as run.set does
	const shots = "mac:shots"
	for _, q := range []sqltext.SQL{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'one', 'a1', 'p1', 1, 'p1'), (2, 'two', 'a2', 'p1', 1, 'p1')",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'RUNNING', 1, 1), ('a2', 'RUNNING', 1, 2)",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if l, err := d.leases.Take(nil, shots, "a1", true, 0, time.Minute); err != nil || l == nil {
		t.Fatalf("a1: %v %v", l, err)
	}
	_, err := d.leases.Take(nil, shots, "a2", true, 0, time.Minute)
	var bl *leases.Blocked
	if !errors.As(err, &bl) || bl.Task != 2 {
		t.Fatalf("a2: %v", err)
	}
	if bs, err := db.TaskBlockers(d.db, 2); err != nil || len(bs) != 1 || bs[0].ID != bl.Gate || bs[0].Owner != db.Gate {
		t.Fatalf("blockers %+v %v", bs, err)
	}
	d.leases.Check(nil) // the board still reads T2 as a2's, so the ask stays
	if q := d.leases.View(); len(q) != 2 || q[1].Kind != shots || q[1].Max != 1 || len(q[1].Queue) != 1 || q[1].Queue[0].Task != 2 {
		t.Fatalf("after a check: %+v", q)
	}
	d.leases.ReleaseAgent("a1", "", false, "the session ended")
	if bs, _ := db.TaskBlockers(d.db, 2); len(bs) != 0 {
		t.Fatalf("still blocked: %+v", bs)
	}
	if l, err := d.leases.Take(nil, shots, "a2", true, 0, time.Minute); err != nil || l == nil || l.Reserved() {
		t.Fatalf("a2 again: %+v %v", l, err)
	}
}

func TestDeferredGrantAfterStrayGateCheck(t *testing.T) {
	const hold, all, wired = true, false, true
	d, agents := tellDaemon(t, wired)
	first := teamtest.Key(t, d.cfg.Home, "alice")
	second := teamtest.Key(t, d.cfg.Home, "bob")
	if err := runs.Set(d.db, runs.Run{Name: "shots", Cmds: []string{"@browser"}, AtOnce: 1, SetBy: first}); err != nil {
		t.Fatal(err)
	}
	d.runs.Changed()
	for _, entry := range []struct {
		agent string
		task  int
	}{{first, 1}, {second, 2}} {
		if _, err := d.db.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(?, 'work', ?, 'p1', 1, 'p1')", entry.task, entry.agent); err != nil {
			t.Fatal(err)
		}
		if _, err := d.db.Exec("INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, ?)", entry.agent, entry.task); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.leases.Take(nil, "mac:shots", first, hold, 0, time.Minute); err != nil {
		t.Fatal(err)
	}
	_, err := d.leases.Take(nil, "mac:shots", second, hold, 0, time.Minute)
	var blocked *leases.Blocked
	if !errors.As(err, &blocked) {
		t.Fatalf("expected gate: %v", err)
	}
	if _, err := d.db.Exec("UPDATE tasks SET created_at = 1 WHERE id = ?", blocked.Gate); err != nil {
		t.Fatal(err)
	}
	told := func() int {
		agents.mu.Lock()
		defer agents.mu.Unlock()
		return len(agents.typed[second])
	}
	before := told()
	_, tell := d.leases.EndAgent(first, "", all, "ended")
	d.leases.Check(nil)
	tell()
	if blockers, err := db.TaskBlockers(d.db, 2); err != nil || len(blockers) != 0 {
		t.Fatalf("gate still blocks: %+v %v", blockers, err)
	}
	reserved := false
	for _, pool := range d.leases.View() {
		if pool.Kind == "mac:shots" && len(pool.Held) == 1 && pool.Held[0].Reserved() {
			reserved = true
		}
	}
	if !reserved {
		t.Fatal("reservation was lost")
	}
	// The daemon's own lease check may close the gate first, and then tells on its own goroutine.
	waitTrue(t, "the task holder got no notice", hangWait, func() bool { return told() > before })
	if notices := told() - before; notices != 1 {
		t.Fatalf("task holder got %d notices", notices)
	}
}
