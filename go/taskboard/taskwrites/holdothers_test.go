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
