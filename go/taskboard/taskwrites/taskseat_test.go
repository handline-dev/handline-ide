package taskwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// A task goes to the seat of the person it answers to (addr.TaskPerson), and keeps that person through the chain an agent opens: Kim's
// task for the founder's worker goes to her seat of it, and what that seat opens or hands on goes to her seats of the next agents. The
// land_by agent keeps one seat and takes everyone's handoffs; the founder's own task stays on the agent's own row.
func TestATasksSeatFollowsItsPersonThroughTheChain(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/helper", "gp/lander")
	worker, helper, lander := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/helper"), teamtest.Key(t, home, "gp/lander")
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	gp, _, _ := team.WorkspaceID(d, "gp")
	if err := team.SetRule(d, gp, team.RuleLandBy, lander, "p1", 1); err != nil {
		t.Fatal(err)
	}
	as := writesAs(t, d, home, &fakeTeller{db: d})
	seatOf := func(agent string) string {
		t.Helper()
		_, seat, err := team.FindSeat(d, agent, "p2")
		if err != nil {
			t.Fatal(err)
		}
		return seat
	}
	ownerOf := func(tid int64) string {
		t.Helper()
		task, err := db.GetTask(d, tid)
		if err != nil {
			t.Fatal(err)
		}
		return task.Owner
	}
	open := func(by, params string) int64 {
		t.Helper()
		r := as(by, "task.new", params)
		res, ok := r["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s: %v", params, r)
		}
		return int64(res["task"].(float64))
	}

	kims := open("", fmt.Sprintf(`"owner":%q,"title":"for Kim","reporter":"p2",`, worker))
	kw := seatOf(worker)
	if kw == "" || kw == worker || ownerOf(kims) != kw {
		t.Fatalf("Kim's task went to %s, her seat of the worker is %q", ownerOf(kims), kw)
	}
	child := open(kw, fmt.Sprintf(`"owner":%q,"title":"a part","parent":%d,`, helper, kims))
	loose := open(kw, fmt.Sprintf(`"owner":%q,"title":"on the side",`, helper))
	kh := seatOf(helper)
	if kh == "" || kh == helper || ownerOf(child) != kh || ownerOf(loose) != kh {
		t.Fatalf("what Kim's seat opened went to %s and %s, her seat of the helper is %q", ownerOf(child), ownerOf(loose), kh)
	}
	okSaid(t, as(kh, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"back to you",`, child, worker)))
	if ownerOf(child) != kw {
		t.Fatalf("a handoff to the worker of Kim's part went to %s, not her seat %s", ownerOf(child), kw)
	}
	okSaid(t, as(kw, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"land it",`, kims, lander)))
	if ownerOf(kims) != lander || seatOf(lander) != lander {
		t.Fatalf("Kim's finish went to %s; the land_by agent's seat of hers is %q", ownerOf(kims), seatOf(lander))
	}
	mine := open("", fmt.Sprintf(`"owner":%q,"title":"the founder's",`, worker))
	if ownerOf(mine) != worker {
		t.Fatalf("the founder's own task went to %s", ownerOf(mine))
	}
}
