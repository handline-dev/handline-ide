package compose

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/supervisor"
)

const cacheServes = false

func TestMovedHeadIsHeldByTheRealDeliveryAndFreshRule(t *testing.T) {
	ft := newFakeTerminals()
	p, _, env, _ := wiredWith(t, ft)
	agent := teamtest.Key(t, p.home, "alice")
	task := heldTask(t, p.db, agent, "p1")
	storetest.Exec(t, p.db, "UPDATE tasks SET claim = 1 WHERE id = ?", task)
	storetest.Exec(t, p.db, "UPDATE agent_state SET state = 'IDLE', terminal = '%1', closed_at = NULL WHERE agent = ?", agent)
	sent, err := env.DeliverQueued(p.db, agent)
	if err != nil || sent {
		t.Fatalf("delivery: %v %v", sent, err)
	}
	current, held, err := db.CurrentTask(p.db, agent)
	if err != nil || !held || current != task {
		t.Fatalf("current: %d %v %v", current, held, err)
	}
	owed, err := p.LC.Manager.FreshOwed(p.db, agent, cacheServes, nil)
	if err != nil || !owed {
		t.Fatalf("fresh owed: %v %v", owed, err)
	}
}

// The delivery and the wake ask the tick whether bob's next task, which only agents gave him, waits for a fresh session.
func TestTheDeliveryAndTheWakeAskWhetherANextTaskWaitsForAFreshSession(t *testing.T) {
	p, home := rig(t)
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	_ = sessiontest.Set(p.db, "bob", states.Idle, 0, "")
	p.db.Exec("UPDATE agent_state SET terminal = 'pane' WHERE agent = 'bob'")
	p.db.Exec("INSERT INTO tasks(title, owner, opened_by, created_at, done_evidence, done_at) VALUES('done', 'bob', 'lead', 1, 'ok', 100)")
	tid, _ := db.NewTask(p.db, "next", "bob", "lead", 0, db.DefaultPriority, "", 0, "")
	rid, _ := db.AddRequest(p.db, db.NewRequest{Requester: "lead", Target: "bob", Body: "do it", Kind: "task"})
	db.LinkRequest(p.db, tid, rid)
	if held, err := lc.Env.FreshHeld(p.db, "bob", rid); !held || err != nil {
		t.Fatalf("held %v, %v", held, err)
	}
	// Closed, its wake starts the fresh session instead.
	if _, err := p.db.Exec("UPDATE agent_state SET closed_at = 200 WHERE agent = 'bob'"); err != nil {
		t.Fatal(err)
	}
	if owed, err := p.LC.Manager.FreshOwed(p.db, "bob", cacheServes, nil); !owed || err != nil {
		t.Fatalf("owed %v, %v", owed, err)
	}
}

// A workspace's land_by agent is never held for a fresh session: its handoffs are told at once, as one batch it can stack; another
// agent's next task still waits for the fresh session.
func TestTheLandByAgentsTaskIsNeverHeldForAFreshSession(t *testing.T) {
	p, home := rig(t)
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	for _, agent := range []string{"a1", "a2"} {
		if err := sessiontest.Set(p.db, agent, states.Idle, 0, ""); err != nil {
			t.Fatal(err)
		}
		storetest.Exec(t, p.db, "UPDATE agent_state SET terminal = 'pane' WHERE agent = ?", agent)
		storetest.Exec(t, p.db, "INSERT INTO tasks(title, owner, opened_by, created_at, done_evidence, done_at) VALUES('done', ?, 'lead', 1, 'ok', 100)", agent)
	}
	var ws int64
	if err := p.db.QueryRow("SELECT workspace FROM agents WHERE id = 1").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(p.db, ws, team.RuleLandBy, "a1", "test", 1); err != nil {
		t.Fatal(err)
	}
	next := func(agent string) int64 {
		tid, _ := db.NewTask(p.db, "next", agent, "lead", 0, db.DefaultPriority, "", 0, "")
		rid, _ := db.AddRequest(p.db, db.NewRequest{Requester: "lead", Target: agent, Body: "do it", Kind: "task"})
		if err := db.LinkRequest(p.db, tid, rid); err != nil {
			t.Fatal(err)
		}
		return rid
	}
	if held, err := lc.Env.FreshHeld(p.db, "a1", next("a1")); held || err != nil {
		t.Fatalf("land_by agent held %v, %v", held, err)
	}
	if held, err := lc.Env.FreshHeld(p.db, "a2", next("a2")); !held || err != nil {
		t.Fatalf("other agent held %v, %v", held, err)
	}
}
