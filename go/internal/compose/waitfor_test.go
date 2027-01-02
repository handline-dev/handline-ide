package compose

import (
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/scheduler/tick"
)

// The card a stuck wait raised for the founder is really marked done once the wait is dropped.
func TestAStuckWaitsCardIsDoneOnceTheWaitIsDropped(t *testing.T) {
	p, lc, _, _ := wired(t)
	home := p.home
	alice := teamtest.Key(t, home, "alice")
	env := lc.Env
	t.Cleanup(env.Wait)
	var ids []int64
	for _, title := range []string{"the waiter", "the blocker"} {
		id, err := dbpkg.NewTask(p.db, title, actor.OwnerKey, alice, 0, dbpkg.DefaultPriority, "", 0, "")
		scanned(t, err)
		ids = append(ids, id)
	}
	scanned(t, dbpkg.AddBlock(p.db, ids[0], ids[1]))
	_, err := p.db.Exec("UPDATE tasks SET discarded_by = ? WHERE id = ?", alice, ids[1])
	scanned(t, err)
	wait := &tick.WaitFor{Ports: waitPorts{env: env, home: home, log: t.Logf}, Log: func(string) {}}
	scanned(t, wait.Sweep(p.db, 1))
	cards, err := dbpkg.OpenDecisionCardIDs(p.db, alice, "[wait-for] ", nil)
	scanned(t, err)
	if len(cards) != 1 {
		t.Fatalf("a person holds the waiter, so one card: %v", cards)
	}
	_, err = p.db.Exec("DELETE FROM task_blocks")
	scanned(t, err)
	scanned(t, wait.Sweep(p.db, 2))
	cards, err = dbpkg.OpenDecisionCardIDs(p.db, alice, "[wait-for] ", nil)
	scanned(t, err)
	if len(cards) != 0 {
		t.Fatalf("the card stays open: %v", cards)
	}
}

// The agent's word is a say, which wakes a closed agent, not a notice waiting for its next turn.
func TestAStuckWaitIsSaidToItsAgent(t *testing.T) {
	p, lc, _, _ := wired(t)
	home := p.home
	alice := teamtest.Key(t, home, "alice")
	env := lc.Env
	t.Cleanup(env.Wait)
	scanned(t, waitPorts{env: env, home: home, log: t.Logf}.Tell(p.db, alice, "[wait-for] stuck"))
	var n int
	scanned(t, p.db.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND kind = 'say' AND notice IS NULL", alice).Scan(&n))
	if n != 1 {
		t.Fatalf("says to alice: %d", n)
	}
}
