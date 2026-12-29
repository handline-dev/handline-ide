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
	"github.com/handline/handline/go/taskboard/landok"
)

// checkOn sets the workspace's screen_check_by rule to the env's checker.
func (e *screenEnv) checkOn() {
	e.t.Helper()
	gp, _, _ := team.WorkspaceID(e.d, "gp")
	if err := team.SetRule(e.d, gp, team.RuleScreenCheckBy, e.checker, "p1", 1); err != nil {
		e.t.Fatal(err)
	}
}

// checkerHands is the checker's handoff of task id to `to` with a note and the two pictures a screen finish carries.
func (e *screenEnv) checkerHands(id int, to string) string {
	e.t.Helper()
	dir := paths.AgentDir(e.home, "gp/checker")
	var files []string
	for _, name := range []string{"before.png", "after.png"} {
		files = append(files, filepath.Join(dir, name))
		if err := os.WriteFile(files[len(files)-1], []byte("\x89PNG\r\n\x1a\n"+name), 0o600); err != nil {
			e.t.Fatal(err)
		}
	}
	list, _ := json.Marshal(files)
	r := e.as(e.checker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"looked at it","files":%s,`, id, to, list))
	if s := errText(r); s != "" {
		return s
	}
	res, _ := r["result"].(map[string]any)
	return fmt.Sprint(res["said"])
}

// ready is whether task id is Ready for the founder now.
func (e *screenEnv) ready(id int) bool {
	e.t.Helper()
	r, err := db.TaskReview(e.d, int64(id))
	if err != nil {
		e.t.Fatal(err)
	}
	return r != nil && r.Ready
}

func (e *screenEnv) checks(id int, state string) int {
	e.t.Helper()
	return count(e.t, e.d, "SELECT COUNT(*) FROM events WHERE kind = ? AND json_extract(payload, '$.task_id') = ? AND json_extract(payload, '$.state') = ?",
		screenCheckKind, id, state)
}

// With screen_check_by off a screen finish is Ready for the founder as ever; on, it goes to the check agent first, which passes it (its own
// finish to the land_by agent makes the Ready, keeping the summary) or sends it back to the maker, and a newer finish asks again.
func TestAScreenFinishGoesToTheCheckAgentBeforeTheFounder(t *testing.T) {
	e := newScreenEnv(t)
	e.task(9)
	e.write("apps/web/src/off.tsx", 3)
	e.commit(9)
	if got := e.finish(9, withRecord); !strings.Contains(got, "is Ready for human") || e.checks(9, checkAsked) != 0 {
		t.Fatalf("rule off: %q", got)
	}

	e.checkOn()
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.commit(1)
	got := e.finish(1, withRecord)
	if !strings.Contains(got, "for a design check before it is Ready for the owner") || e.holder(1) != e.checker || e.checks(1, checkAsked) != 1 {
		t.Fatalf("rule on: %q, held by %s", got, e.holder(1))
	}
	if e.ready(1) {
		t.Fatal("Ready while the check is open")
	}
	if open, err := openScreenCheck(e.d, 1); err != nil || open == nil || open.builder != e.worker || open.checker != e.checker {
		t.Fatalf("%+v %v (worker %s, checker %s)", open, err, e.worker, e.checker)
	}

	// Sent back: the task returns to the maker, with pictures, and no Ready was made.
	pic := filepath.Join(paths.AgentDir(e.home, "gp/checker"), "seen.png")
	if err := os.WriteFile(pic, []byte("\x89PNG\r\n\x1a\nseen"), 0o600); err != nil {
		t.Fatal(err)
	}
	files := fmt.Sprintf(`"files":[%q],`, pic)
	if r := e.as(e.checker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"the badge is 2px off the picture",%s`, e.worker, files)); errText(r) != "" {
		t.Fatal(errText(r))
	}
	if e.holder(1) != e.worker || e.checks(1, checkSentBack) != 1 || e.ready(1) {
		t.Fatalf("sent back: held by %s", e.holder(1))
	}
	if open, _ := openScreenCheck(e.d, 1); open != nil {
		t.Fatalf("still open: %+v", open)
	}

	// A newer finish asks the check again; its pass is its own finish to the lander, which makes the founder's Ready.
	execArgs(t, e.d, "UPDATE tasks SET delivered_at = 100 WHERE id = 1")
	e.edit("apps/web/src/new.tsx", 1, 2, "fixed")
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "design check") || e.checks(1, checkAsked) != 2 {
		t.Fatalf("a newer finish: %q", got)
	}
	got = e.checkerHands(1, e.lander)
	if !strings.Contains(got, "is Ready for human") || e.checks(1, checkPassed) != 1 || !e.ready(1) {
		t.Fatalf("the pass: %q", got)
	}
	if open, _ := openScreenCheck(e.d, 1); open != nil {
		t.Fatalf("still open after the pass: %+v", open)
	}
}

// A fix with its record goes on with an automatic OK and is not checked; a task the check agent finishes itself is not checked either.
func TestTheDesignCheckSkipsAnAutomaticOKAndItsOwnAgent(t *testing.T) {
	e := newScreenEnv(t)
	e.checkOn()
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "automatic approval") || e.checks(1, checkAsked) != 0 {
		t.Fatalf("an automatic OK: %q", got)
	}
	gp, _, _ := team.WorkspaceID(e.d, "gp")
	if err := team.SetRule(e.d, gp, team.RuleScreenCheckBy, e.worker, "p1", 2); err != nil {
		t.Fatal(err)
	}
	e.task(2)
	e.write("apps/web/src/new2.tsx", 3)
	e.commit(2)
	if got := e.finish(2, withRecord); !strings.Contains(got, "is Ready for human") || e.checks(2, checkAsked) != 0 {
		t.Fatalf("its own check agent: %q", got)
	}
}

func TestNoScreenDrawingNeedsAnotherAgentsPass(t *testing.T) {
	e := newScreenEnv(t)
	e.checkOn()
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.commit(1)
	finish := func(agent string) map[string]any {
		return e.as(agent, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"checked","no_screen":"no visible change",`, e.lander))
	}
	if r := finish(e.worker); errText(r) != "" || e.holder(1) != e.checker {
		t.Fatalf("check requested: %v", r)
	}
	if r := finish(e.checker); errText(r) != "" {
		t.Fatalf("checker pass: %v", r)
	}
	r := e.review(1)
	if !r.OK || !r.Auto || r.NoScreen != "no visible change" || e.holder(1) != e.lander {
		t.Fatalf("automatic approval: %+v", r)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("land check: %+v %v", u, err)
	}
	var note string
	if err := e.d.QueryRow("SELECT json_extract(payload, '$.note') FROM events WHERE kind = 'task_handoff' ORDER BY id DESC LIMIT 1").Scan(&note); err != nil || !strings.Contains(note, "no visible change") {
		t.Fatalf("lander note: %q, %v", note, err)
	}
}

func TestNoScreenWithoutDrawingGoesStraightToLander(t *testing.T) {
	e := newScreenEnv(t)
	e.checkOn()
	e.task(1)
	e.edit("apps/web/src/b.ts", 0, 1, "nonvisual")
	e.commit(1)
	r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built","no_screen":"no visible change",`, e.lander))
	if errText(r) != "" || e.holder(1) != e.lander || !e.review(1).Auto || e.checks(1, checkAsked) != 0 {
		t.Fatalf("handoff: %v", r)
	}
	if u, err := landok.Find(e.d, e.repo, e.git("rev-parse", "main"), e.git("rev-parse", "t1")); err != nil || len(u) != 0 {
		t.Fatalf("land check: %+v %v", u, err)
	}
}

func TestNoScreenCheckCanPassWithPicturesOrSendBack(t *testing.T) {
	for _, sendBack := range []bool{false, true} {
		t.Run(fmt.Sprint(sendBack), func(t *testing.T) {
			e := newScreenEnv(t)
			e.checkOn()
			e.task(1)
			e.edit("apps/web/src/a.tsx", 0, 1, "nonvisual")
			e.commit(1)
			r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built","no_screen":"no visible change",`, e.lander))
			if errText(r) != "" || e.holder(1) != e.checker {
				t.Fatalf("check: %v", r)
			}
			if sendBack {
				if got := e.checkerHands(1, e.worker); !strings.Contains(got, "handed") || e.checks(1, checkSentBack) != 1 {
					t.Fatalf("send back: %s", got)
				}
			} else if got := e.checkerHands(1, e.lander); !strings.Contains(got, "Ready for human") || !e.ready(1) {
				t.Fatalf("picture pass: %s", got)
			}
		})
	}
}

func TestNoScreenJudgesFilesSinceTheOwnersOK(t *testing.T) {
	for _, drawing := range []bool{false, true} {
		t.Run(fmt.Sprint(drawing), func(t *testing.T) {
			e := newScreenEnv(t)
			e.task(1)
			e.edit("apps/web/src/a.tsx", 0, 1, "first")
			e.commit(1)
			if got := e.finish(1, noRecord); !strings.Contains(got, "Ready for human") {
				t.Fatal(got)
			}
			e.okd(1)
			e.checkOn()
			if drawing {
				e.write("apps/web/src/new.svg", 1)
			} else {
				e.edit("apps/web/src/b.ts", 0, 1, "nonvisual")
			}
			e.commit(1)
			r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built","no_screen":"no visible change",`, e.lander))
			if errText(r) != "" {
				t.Fatal(errText(r))
			}
			want := e.lander
			if drawing {
				want = e.checker
			}
			if got := e.holder(1); got != want {
				t.Fatalf("holder %s, want %s: %v", got, want, r)
			}
		})
	}
}
