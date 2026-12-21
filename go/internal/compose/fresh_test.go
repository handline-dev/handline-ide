package compose

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/taskboard/supervisor"
)

const cacheServes = false

// The delivery and the wake ask the tick whether bob's next task, which only agents gave him, waits for a fresh session.
func TestTheDeliveryAndTheWakeAskWhetherANextTaskWaitsForAFreshSession(t *testing.T) {
	p, home := rig(t)
	lc := p.Lifecycle(cfgOf(p), LifecycleConfig{Env: &supervisor.Env{DB: p.db, Home: home, Log: func(string, ...any) {}}})
	db.SetAgentState(p.db, "bob", states.Idle, 0, "")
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
