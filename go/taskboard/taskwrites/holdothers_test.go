package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// holdOn is hold_others_tasks set on.
const holdOn = true

// With hold_others_tasks on, a task another person's agent gives an agent waits as a draft until the agent's owner runs it; nobody else
// may run it. A task from the agent's own side, or with the rule off, goes out as it is.
func TestAnotherPersonsTaskWaitsForTheAgentsOwnerToRunIt(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/kims")
	worker, kims := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/kims")
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE agents SET owner = 'p2' WHERE 'a' || id = '"+kims+"'")
	as := writesAs(t, d, home, &fakeTeller{db: d})
	open := func(by, title string) (int64, string) {
		t.Helper()
		r := as(by, "task.new", fmt.Sprintf(`"owner":%q,"title":%q,`, worker, title))
		res, ok := r["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s: %v", title, r)
		}
		tid := int64(res["task"].(float64))
		task, err := db.GetTask(d, tid)
		if err != nil {
			t.Fatal(err)
		}
		st, _ := db.TaskState(d, task)
		return tid, st
	}
	if _, st := open(kims, "off"); st == "draft" {
		t.Fatal("held with the rule off")
	}
	gp, _, _ := team.WorkspaceID(d, "gp")
	if err := team.SetRule(d, gp, team.RuleHoldOthersTasks, holdOn, "p1", 1); err != nil {
		t.Fatal(err)
	}
	if _, st := open("", "the owner's own"); st == "draft" {
		t.Fatal("the agent's owner's task was held")
	}
	tid, st := open(kims, "Kim's agent's")
	if st != "draft" {
		t.Fatalf("Kim's agent's task for the owner's agent: %s", st)
	}
	run := func(by string) string { return errText(as(by, "task.queue", fmt.Sprintf(`"tasks":[%d],`, tid))) }
	if got := run(kims); !strings.Contains(got, "waits for") {
		t.Fatalf("Kim's agent ran it: %q", got)
	}
	if got := run(worker); !strings.Contains(got, "waits for") {
		t.Fatalf("the owner's agent ran it: %q", got)
	}
	if got := run(""); got != "" {
		t.Fatalf("the owner runs it: %q", got)
	}
}

// With hold_others_tasks on, a handoff onto another person's agent waits on that person's turn, and the agent is asked nothing until
// their pass; a handoff to the land_by agent, or with the rule off, goes straight. A reassign of an asked task there is refused.
func TestAHandoffOntoAnotherPersonsAgentWaitsForItsOwner(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/kims", "gp/lander")
	worker, kims, lander := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/kims"), teamtest.Key(t, home, "gp/lander")
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"UPDATE agents SET owner = 'p2' WHERE 'a' || id = '"+kims+"'")
	as := writesAs(t, d, home, &fakeTeller{db: d})
	open := func(title string) int64 {
		t.Helper()
		r := as(kims, "task.new", fmt.Sprintf(`"owner":%q,"title":%q,`, kims, title))
		res, ok := r["result"].(map[string]any)
		if !ok {
			t.Fatalf("%s: %v", title, r)
		}
		return int64(res["task"].(float64))
	}
	seatOf := func(agent, person string) string { // a task keeps its person: Kim's work goes to Kim's seat of the founder's worker
		t.Helper()
		_, seat, err := team.FindSeat(d, agent, person)
		if err != nil {
			t.Fatal(err)
		}
		return seat
	}
	asked := func(tid int64) int {
		t.Helper()
		var n int
		if err := d.QueryRow("SELECT COUNT(*) FROM requests r JOIN task_requests l ON l.request_id = r.id WHERE l.task_id = ? AND r.target = ?",
			tid, seatOf(worker, "p2")).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	ownerOf := func(tid int64) string {
		t.Helper()
		task, err := db.GetTask(d, tid)
		if err != nil {
			t.Fatal(err)
		}
		return task.Owner
	}
	handoff := func(tid int64, to string) map[string]any {
		return as(kims, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"yours now",`, tid, to))
	}

	off := open("off")
	okSaid(t, handoff(off, worker))
	if ownerOf(off) != seatOf(worker, "p2") || asked(off) != 1 {
		t.Fatalf("with the rule off the handoff did not go straight: owner %s, asked %d", ownerOf(off), asked(off))
	}

	gp, _, _ := team.WorkspaceID(d, "gp")
	for _, r := range []struct {
		key string
		v   any
	}{{team.RuleHoldOthersTasks, holdOn}, {team.RuleLandBy, lander}} {
		if err := team.SetRule(d, gp, r.key, r.v, "p1", 1); err != nil {
			t.Fatal(err)
		}
	}

	held := open("held")
	if said := okSaid(t, handoff(held, worker)); !strings.Contains(said, "waits for") {
		t.Fatalf("handoff said %q", said)
	}
	turns, err := db.Turns(d, held)
	if err != nil || len(turns) != 1 || turns[0].Agent != "p1" || turns[0].PassTo != seatOf(worker, "p2") {
		t.Fatalf("turns %+v, %v", turns, err)
	}
	if asked(held) != 0 {
		t.Fatal("the worker was asked before its owner passed")
	}
	okSaid(t, as("", "task.turn.pop", fmt.Sprintf(`"task":%d,"outcome":"pass",`, held)))
	if ownerOf(held) != seatOf(worker, "p2") || asked(held) != 1 {
		t.Fatalf("the owner's pass did not hand it on: owner %s, asked %d", ownerOf(held), asked(held))
	}

	land := open("to land")
	okSaid(t, handoff(land, lander))
	if ownerOf(land) != lander {
		t.Fatalf("the handoff to the land_by agent was held: owner %s", ownerOf(land))
	}

	asked2 := open("asked of Kim")
	okSaid(t, as(kims, "task.comment.add", fmt.Sprintf(`"task":%d,"text":"which way?","turn":"p2",`, asked2)))
	if got := errText(handoff(asked2, worker)); !strings.Contains(got, "acting on it now") {
		t.Fatalf("a handoff under Kim's open question: %q", got)
	}

	r := as(worker, "task.new", fmt.Sprintf(`"owner":%q,"title":"later first",`, worker))
	later := int64(r["result"].(map[string]any)["task"].(float64))
	okSaid(t, as(worker, "task.comment.add", fmt.Sprintf(`"task":%d,"text":"look at it","later":"p1",`, later)))
	okSaid(t, as(worker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"yours",`, later, kims)))
	okSaid(t, as("", "task.turn.pop", fmt.Sprintf(`"task":%d,"outcome":"pass",`, later)))
	if turns, err := db.Turns(d, later); err != nil || len(turns) != 1 || turns[0].Agent != "p2" || turns[0].PassTo != seatOf(kims, "p1") {
		t.Fatalf("after the later steps, the handoff did not wait for Kim: %+v, %v", turns, err)
	}

	moved := open("reassigned")
	if got := errText(as(kims, "task.edit", fmt.Sprintf(`"task":%d,"owner":%q,`, moved, worker))); !strings.Contains(got, "hl task handoff") {
		t.Fatalf("reassign onto another person's agent: %q", got)
	}
}
