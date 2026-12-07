package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// sendBackFixture is a workspace with a worker whose four story parts each have a commit, another agent, and a land_by agent.
type sendBackFixture struct {
	d                     *sql.DB
	as                    func(agent, method, params string) map[string]any
	worker, other, lander string
	never                 func()
	level                 func() string
	finish                func(task int, report string)
	review                func(task int64) db.Review
	comment               func(task int, text, owner string) (said, why string)
	owns                  func(task int, agent string) bool
}

func newSendBackFixture(t *testing.T) sendBackFixture {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/other", "gp/lander")
	homes.Store(d, home)
	commit := workRepo(t, home, "gp/worker")
	k := func(n string) string { return teamtest.Key(t, home, n) }
	worker, other, lander := k("gp/worker"), k("gp/other"), k("gp/lander")
	gp, _, _ := team.WorkspaceID(d, "gp")
	if err := team.SetRule(d, gp, team.RuleLandBy, lander, "p1", 1); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 4; id++ {
		commit(id, fmt.Sprintf("go/p%d.go", id))
		exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'part', %q, 'gp', 1)", id, worker),
			fmt.Sprintf(`INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id": %d, "draft": true}')`, id))
	}
	f := &fakeTeller{db: d}
	as := writesAs(t, d, home, f)
	model, _ := team.NewRosterOn(d, home).Model(worker)
	never := func() {
		if err := db.SetReviewLevel(d, worker, db.WorkDaemon, model, db.LevelNever, "p1", "set", 0); err != nil {
			t.Fatal(err)
		}
	}
	never()
	level := func() string { l, _ := db.ReviewLevel(d, worker, db.WorkDaemon, model); return l.Level }
	finish := func(task int, report string) {
		t.Helper()
		if got := errText(as(worker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"built it",%s`, task, lander, report))); got != "" {
			t.Fatalf("T%d: %s", task, got)
		}
	}
	review := func(task int64) db.Review {
		t.Helper()
		r, err := db.TaskReview(d, task)
		if err != nil || r == nil {
			t.Fatal(r, err)
		}
		return *r
	}
	comment := func(task int, text, owner string) (string, string) {
		t.Helper()
		res := as("", "task.comment.add", fmt.Sprintf(`"task":%d,"text":%q,"owner":%q,`, task, text, owner))
		if r, _ := res["result"].(map[string]any); r != nil {
			return named(d, r["said"].(string)), ""
		}
		return "", errText(res)
	}
	owns := func(task int, agent string) bool {
		return count(t, d, fmt.Sprintf("SELECT COUNT(*) FROM tasks WHERE id = %d AND owner = %q", task, agent)) == 1
	}

	return sendBackFixture{d: d, as: as, worker: worker, other: other, lander: lander, never: never, level: level, finish: finish, review: review,
		comment: comment, owns: owns}
}

// The founder's comment that gives a task waiting on their verdict to another agent is a Send back to that agent: the Redo verdict, the
// finisher's level to every and the finisher told, the picked agent given the task with the note and the finished change. To the
// finisher it is a plain Send back.
func TestAssigningATaskThatWaitsOnTheFounderSendsItBack(t *testing.T) {
	x := newSendBackFixture(t)
	d, worker, other, finish, review, comment, owns, level := x.d, x.worker, x.other, x.finish, x.review, x.comment, x.owns, x.level
	// To another agent.
	finish(1, `"tests":"pass",`) // no check: Ready whatever the level
	if !review(1).Ready {
		t.Fatal("T1 not Ready")
	}
	if said, why := comment(1, "the badge overlaps", other); said != "T1 sent back (1×) and given to gp/other" {
		t.Fatalf("%q %q", said, why)
	}
	if r := review(1); r.Ready || r.Redo != 1 || !owns(1, other) || count(t, d, "SELECT COUNT(*) FROM task_turns WHERE task_id = 1") != 0 {
		t.Fatalf("after the send back: %+v", r)
	}
	if level() != db.LevelEvery {
		t.Errorf("the finisher's level stayed %s", level())
	}
	var given string
	_ = d.QueryRow("SELECT body FROM requests WHERE target = ? AND kind = 'task' ORDER BY id DESC LIMIT 1", other).Scan(&given)
	if r := review(1); r.Delivery == "" || !strings.Contains(given, "Sent back by the founder, 1× (comment ") ||
		!strings.Contains(given, "the badge overlaps"+r.Delivery+"\n\nContinue on it or start over") {
		t.Errorf("the picked agent is not given the note and the finished change: %q", given)
	}
	if count(t, d, fmt.Sprintf("SELECT COUNT(*) FROM requests WHERE target = %q AND kind = 'say' AND body LIKE "+
		"'T1 sent back by the founder, 1× (comment %%), and given to %%: the badge overlaps'", worker)) != 1 {
		t.Error("the finisher is not told once")
	}

	// To the finisher: a plain Send back.
	finish(2, `"tests":"pass",`)
	if said, why := comment(2, "again", worker); said != "T2 sent back to gp/worker (1×)" {
		t.Fatalf("%q %q", said, why)
	}
	if acting, _ := db.Acting(d, 2); acting != worker || review(2).Redo != 1 {
		t.Fatalf("acting %s", acting)
	}

}

// Giving a task Ready for the founder to its land_by agent is refused; after an automatic OK, Send back with to gives it on while the land_by
// agent holds it.
func TestAssigningATaskThatWaitsOnTheFounderIsNoApproval(t *testing.T) {
	x := newSendBackFixture(t)
	as, worker, other, lander, finish, review, comment, owns := x.as, x.worker, x.other, x.lander, x.finish, x.review, x.comment, x.owns
	// To the land_by agent: refused, still Ready.
	finish(3, `"tests":"pass",`)
	if _, why := comment(3, "land it", lander); !strings.Contains(why, "Approve hands it to") {
		t.Errorf("to the land_by agent: %q", why)
	}
	if got := errText(as("", "task.comment.add", fmt.Sprintf(`"task":3,"text":"ask","turn":%q,`, other))); got != "T3 is Ready for you: answer it with Approve or Send back" {
		t.Errorf("a turn on a Ready task: %q", got)
	}
	if !review(3).Ready || !owns(3, worker) {
		t.Fatal("a refused assign moved the Ready task")
	}
	if got := errText(as("", "task.redo", fmt.Sprintf(`"task":3,"note":"redo it","to":%q,`, other))); got != "" || !owns(3, other) {
		t.Fatalf("task.redo to: %q", got)
	}

	// After an automatic OK, while the land_by agent holds it.
	x.never() // the Send back of T3 put it to every
	finish(4, `"checked":"both themes","tests":"pass",`)
	if r := review(4); r.Ready || !r.Auto || !owns(4, lander) {
		t.Fatalf("T4 did not skip: %+v", r)
	}
	if got := errText(as("", "task.redo", fmt.Sprintf(`"task":4,"note":"not this way","to":%q,`, other))); got != "" {
		t.Fatalf("task.redo to after an automatic OK: %q", got)
	}
	if r := review(4); r.Redo != 1 || !owns(4, other) {
		t.Fatalf("after the send back: %+v", r)
	}
}
