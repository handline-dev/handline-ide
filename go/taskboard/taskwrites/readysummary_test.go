package taskwrites

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// summaryOn is the rule summary_required set on.
const summaryOn = true

const changed = `"summary":"Cards say what changed","before":"an English note","now":"a line for you",`

// handoff is the worker's handoff of task id to `to` with the note "built it" and extra params: what the daemon said, or its refusal.
func (e *screenEnv) handoff(id int, to, extra string) string {
	e.t.Helper()
	r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"built it",%s`, id, to, extra))
	if s := errText(r); s != "" {
		return s
	}
	res, _ := r["result"].(map[string]any)
	return fmt.Sprint(res["said"])
}

func (e *screenEnv) draft(id int) {
	e.t.Helper()
	e.task(id)
	exec(e.t, e.d, fmt.Sprintf(`INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id":%d,"draft":true}')`, id))
}

// The summary a finish to the land_by agent gives is kept on its Ready on every path that adds one: held for the founder, a newer finish
// that replaces it (one without a summary leaves none), an automatic approval of a screen fix, and a review level's skip.
func TestAFinishsSummaryIsKeptOnEachReady(t *testing.T) {
	e := newScreenEnv(t)
	summary := func(id int) [3]string { r := e.review(id); return [3]string{r.Summary, r.Before, r.Now} }
	want := [3]string{"Cards say what changed", "an English note", "a line for you"}

	e.draft(2)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(2)
	if got := e.handoff(2, e.lander, changed); !strings.Contains(got, "is Ready for the founder") {
		t.Fatal(got)
	}
	if !e.review(2).Ready || summary(2) != want {
		t.Fatalf("held for the founder: %+v", e.review(2))
	}
	if told := e.tell.comments[len(e.tell.comments)-1]; !strings.Contains(told, `"Cards say what changed\n\nbuilt it"`) {
		t.Fatalf("the comment's tell leads with the line: %s", told)
	}
	e.edit("go/a.go", 1, 2, "more")
	e.commit(2)
	if got := e.handoff(2, e.lander, `"summary":"Cards lead with a line","before":"a note","now":"a line",`); !strings.Contains(got, "is Ready for the founder") {
		t.Fatal(got)
	}
	if got := summary(2); got != [3]string{"Cards lead with a line", "a note", "a line"} {
		t.Fatalf("the replacing Ready: %v", got)
	}
	e.edit("go/a.go", 2, 3, "again")
	e.commit(2)
	if got := e.handoff(2, e.lander, ""); !strings.Contains(got, "is Ready for the founder") || summary(2) != [3]string{} {
		t.Fatalf("a replace with no summary keeps the old one: %q %v", got, summary(2))
	}

	e.git("checkout", "-q", "main")
	e.task(3)
	e.edit("apps/web/src/a.tsx", 10, 12, "fix")
	e.commit(3)
	dir := paths.AgentDir(e.home, "gp/worker")
	eyes, _ := os.ReadFile(filepath.Join(dir, "eyes.md"))
	files, _ := json.Marshal([]string{filepath.Join(dir, "before.png"), filepath.Join(dir, "after.png")})
	if got := e.handoff(3, e.lander, fmt.Sprintf(`"files":%s,"fresh_eyes":%q,%s`, files, eyes, changed)); !strings.Contains(got, "automatic approval") {
		t.Fatal(got)
	}
	if r := e.review(3); !r.OK || !r.Auto || summary(3) != want {
		t.Fatalf("the automatic approval: %+v", r)
	}

	model, _ := team.NewRosterOn(e.d, e.home).Model(e.worker)
	if err := db.SetReviewLevel(e.d, e.worker, db.WorkDaemon, model, db.LevelNever, "p1", "set", 0); err != nil {
		t.Fatal(err)
	}
	e.git("checkout", "-q", "main")
	e.draft(4)
	e.edit("go/a.go", 3, 4, "skip")
	e.commit(4)
	if got := e.handoff(4, e.lander, `"checked":"both themes","tests":"pass",`+changed); !strings.Contains(got, "without the founder") {
		t.Fatal(got)
	}
	if summary(4) != want {
		t.Fatalf("the skip: %+v", e.review(4))
	}
}

// A summary is one line each, all three together, and only with a finish to the land_by agent that adds a Ready; where the task's workspace keeps
// summary_required, such a finish without one is refused before anything is written; with the rule off it goes as before.
func TestSummaryRequiredRefusesAFinishWithoutOne(t *testing.T) {
	e := newScreenEnv(t)
	e.draft(2)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(2)
	for _, c := range [][2]string{
		{`"summary":"Cards say what changed",`, "go together"},
		{`"summary":"two\nlines","before":"a","now":"b",`, "summary is one line"},
		{`"summary":"a","before":"b","now":"c\r",`, ""},
	} {
		if got := e.handoff(2, e.lander, c[0]); c[1] != "" && !strings.Contains(got, c[1]) {
			t.Errorf("%s: %q", c[0], got)
		}
	}
	if got := e.review(2).Now; got != "c" {
		t.Fatalf("a trailing return is trimmed, not a second line: %q", got)
	}

	e.task(3)
	e.edit("go/a.go", 0, 1, "plain")
	e.commit(3)
	if got := e.handoff(3, e.lander, changed); !strings.Contains(got, "carries no summary") {
		t.Fatalf("a summary on a finish that adds no Ready: %q", got)
	}
	if got := e.handoff(3, e.lander, ""); !strings.Contains(got, "handed to") {
		t.Fatalf("with the rule off a finish needs no summary: %q", got)
	}
	exec(t, e.d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(9, 'other', %q, 'gp', 1)", e.lander))
	if got := errText(e.as(e.lander, "task.handoff", fmt.Sprintf(`"task":9,"to":%q,"note":"yours",%s`, e.worker, changed))); !strings.Contains(got, "only a finish to") {
		t.Fatalf("a summary on a handoff to another agent: %q", got)
	}

	gp, _, _ := team.WorkspaceID(e.d, "gp")
	if err := team.SetRule(e.d, gp, team.RuleSummaryRequired, summaryOn, "p1", 1); err != nil {
		t.Fatal(err)
	}
	e.task(5)
	e.edit("go/a.go", 3, 4, "plain")
	e.commit(5)
	if got := e.handoff(5, e.lander, ""); !strings.Contains(got, "handed to") {
		t.Fatalf("under the rule a finish that adds no Ready needs no summary: %q", got)
	}
	e.draft(4)
	e.edit("go/a.go", 2, 3, "draft")
	e.commit(4)
	got := e.handoff(4, e.lander, "")
	for _, w := range []string{"summary_required", "--summary", "--before", "--now", "the founder, in their language"} {
		if !strings.Contains(got, w) {
			t.Errorf("a finish with no summary under the rule: %q", got)
		}
	}
	if n := count(t, e.d, "SELECT (SELECT COUNT(*) FROM task_comments WHERE task_id = 4) + "+
		"(SELECT COUNT(*) FROM events WHERE kind IN ('task_ready', 'task_handoff') AND json_extract(payload, '$.task_id') = 4)"); n != 0 {
		t.Errorf("the refusal wrote %d rows", n)
	}
	if got := e.handoff(4, e.lander, changed); !strings.Contains(got, "is Ready for the founder") {
		t.Errorf("with its summary: %q", got)
	}
	if r := e.review(4); !r.Ready || r.Summary != "Cards say what changed" {
		t.Fatalf("%+v", r)
	}
}
