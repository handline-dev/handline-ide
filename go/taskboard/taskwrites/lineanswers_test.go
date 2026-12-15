package taskwrites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

const xTests = `package x

import "testing"

func TestA(t *testing.T) {
	t.Log("a")
}

func TestB(t *testing.T) {
	t.Log("b")
	t.Log("b2")
}
`

// answersEnv is newScreenEnv with go/x_test.go (TestA, TestB) on main, a story with lines 1-3, and its sub-task, opened as a draft and
// covering lines 1 and 2, on a branch whose change edits TestB's body alone and adds TestC.
func answersEnv(t *testing.T) *screenEnv {
	e := newScreenEnv(t)
	put := func(src string) {
		if err := os.WriteFile(filepath.Join(e.repo, "go/x_test.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		e.git("add", "go/x_test.go")
	}
	put(xTests)
	e.git("commit", "-q", "-m", "tests")
	exec(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(10, 'story', 'gp', 'gp', 1)")
	e.task(1)
	exec(t, e.d, "UPDATE tasks SET parent_task = 10 WHERE id = 1",
		`INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'gp', 'task_new', '{"task_id": 1, "draft": 1}')`,
		"INSERT INTO task_lines(task_id, n, text, at) VALUES(10, 1, 'one', 1), (10, 2, 'two', 1), (10, 3, 'three', 1)",
		"INSERT INTO task_covers(task_id, line_task, n) VALUES(1, 10, 1), (1, 10, 2)")
	put(strings.Replace(xTests, `t.Log("b2")`, `t.Log("b3")`, 1) + "\nfunc TestC(t *testing.T) {}\n")
	e.commit(1)
	return e
}

// handIn is the worker's handoff of T1 to the lander with answers, and after.png attached; what the daemon said, or its refusal.
func (e *screenEnv) handIn(answers string) string {
	e.t.Helper()
	after := filepath.Join(paths.AgentDir(e.home, "gp/worker"), "after.png")
	answers = strings.ReplaceAll(answers, "AFTER", after)
	r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built it","files":[%q],"answers":[%s],`, e.lander, after, answers))
	if s := errText(r); s != "" {
		return s
	}
	res, _ := r["result"].(map[string]any)
	return fmt.Sprint(res["said"])
}

func TestAFinishAnswersItsLinesWithATestItsChangeTouchesOrAPictureOnIt(t *testing.T) {
	e := answersEnv(t)
	for answer, want := range map[string]string{
		`{"n":1,"test":"TestA"}`:             "test TestA in go/x_test.go is not changed by the change",
		`{"n":1,"test":"TestZ"}`:             "no test TestZ in a file of the change",
		`{"n":3,"test":"TestB"}`:             "T1 does not cover line 3: it covers lines 1, 2",
		`{"n":2,"picture":"/elsewhere.png"}`: "line 2: /elsewhere.png is not a file attached on this finish",
	} {
		if got := e.handIn(answer); !strings.Contains(got, want) {
			t.Fatalf("%s: %q", answer, got)
		}
	}
	if got, _ := db.TaskAnswers(e.d, 1); got != nil {
		t.Fatalf("a refused finish keeps nothing: %+v", got)
	}
	// TestB's body alone changed; TestC is new.
	if got := e.handIn(`{"n":1,"test":"TestB"},{"n":1,"test":"TestC"},{"n":2,"picture":"AFTER"}`); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	got, err := db.TaskAnswers(e.d, 1)
	tip := e.git("rev-parse", "t1")
	if err != nil || len(got) != 3 || got[0] != (db.LineAnswer{N: 1, Kind: "test", Name: "TestB", File: "go/x_test.go", Sha: tip, Task: 1}) ||
		got[1].Name != "TestC" || got[2].Kind != "picture" || got[2].Name != "after.png" || got[2].Attachment == "" {
		t.Fatalf("%+v %v", got, err)
	}

	// Sent back: the lines are unanswered until the next finish answers them, and that finish's answers alone count.
	if got := errText(e.as("", "task.redo", fmt.Sprintf(`"task":1,"note":"again","ready":%d,`, e.review(1).Comment))); got != "" {
		t.Fatal(got)
	}
	if got, _ := db.TaskAnswers(e.d, 1); got != nil {
		t.Fatalf("sent back: %+v", got)
	}
	e.edit("go/a.go", 0, 1, "more")
	e.commit(1)
	if got := e.handIn(`{"n":2,"test":"TestC"}`); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	if got, _ := db.TaskAnswers(e.d, 1); len(got) != 1 || got[0].N != 2 || got[0].Name != "TestC" {
		t.Fatalf("the newest finish: %+v", got)
	}
}

// In a language whose tests are not read, a test is taken when a file of the change names it, whole, wherever that language keeps tests.
func TestATestOfAnotherLanguageIsTakenFromAFileOfTheChange(t *testing.T) {
	e := answersEnv(t)
	for p, src := range map[string]string{"src/lib.rs": "#[test]\nfn opens_twice() {}\n", "NOTES.md": "opens_once\n", "ci.yml": "skip: opens_once\n",
		"testdata/out.rs": "opens_once\n"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(e.repo, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(e.repo, p), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		e.git("add", p)
	}
	e.commit(1)
	for _, name := range []string{"opens", "opens_once"} {
		if got := e.handIn(fmt.Sprintf(`{"n":1,"test":%q}`, name)); !strings.Contains(got, "no test "+name+" in a file of the change") {
			t.Fatalf("%s: %q", name, got)
		}
	}
	if got := e.handIn(`{"n":1,"test":"opens_twice"}`); !strings.Contains(got, "is Ready for") {
		t.Fatal(got)
	}
	if got, _ := db.TaskAnswers(e.d, 1); len(got) != 1 || got[0].File != "src/lib.rs" {
		t.Fatalf("%+v", got)
	}
}

func TestADoneAnswersWithItsShotAndATaskNotCoveringALineIsRefused(t *testing.T) {
	e := answersEnv(t)
	shot := filepath.Join(paths.AgentDir(e.home, "gp/worker"), "after.png")
	done := func(answers string) string {
		r := e.as(e.worker, "task.done", fmt.Sprintf(`"task":1,"evidence":"built","repo":%q,"shots":[%q],"answers":[%s],`, e.repo, shot, answers))
		return errText(r)
	}
	exec(t, e.d, "DELETE FROM task_covers")
	if got := done(`{"n":1,"test":"TestB"}`); !strings.Contains(got, "T1 covers no line, so it answers none") {
		t.Fatal(got)
	}
	exec(t, e.d, "INSERT INTO task_covers(task_id, line_task, n) VALUES(1, 10, 1), (1, 10, 2)")
	if got := done(`{"n":1,"test":"TestB"},{"n":2,"picture":"after.png"}`); got != "" {
		t.Fatal(got)
	}
	got, _ := db.TaskAnswers(e.d, 1)
	if len(got) != 2 || got[0].File != "go/x_test.go" || got[1].Shot != 1 || got[1].Name != "after.png" {
		t.Fatalf("%+v", got)
	}
}

func TestATestsBodyIsFromItsOpeningLineToTheLineThatClosesIt(t *testing.T) {
	ts := "describe('x', () => {\n  it('opens', () => {\n    a();\n  });\n  it(\n    \"shuts\",\n    () => {\n      b();\n    },\n  );\n  it('one', () => c());\n  it('two', () => d());\n});\n"
	py := "def test_a(\n    x,\n):\n    a()\n# a note\n    b()\n\ndef test_b():\n    b()\n"
	goRaw := "func TestR(\n\tt *testing.T,\n) {\n\ts := `\nraw\n`\n\t_ = s\n}\n"
	for _, c := range []struct {
		src, lang, name string
		want            string
	}{
		{xTests, "go", "TestB", "[[9 12]]"},
		{goRaw, "go", "TestR", "[[1 8]]"},
		{ts, "ts", "opens", "[[2 4]]"},
		{ts, "ts", "shuts", "[[5 10]]"},
		{ts, "ts", "one", "[[11 11]]"},
		{ts, "ts", "open", "[]"},
		{py, "py", "test_a", "[[1 7]]"},
	} {
		if got := fmt.Sprint(testBodies(c.src, c.lang, c.name)); got != c.want {
			t.Fatalf("%s %s: %s", c.lang, c.name, got)
		}
	}
	spans := touchedLines("@@ -3,2 +3,0 @@\n-x\n@@ -9 +8,2 @@\n+y\n")
	if fmt.Sprint(spans) != "[{3 4 true} {8 9 false}]" {
		t.Fatal(spans)
	}
	// A cut beside a body, the lines either side of it one in and one out, does not change it; a cut inside does, as do added lines.
	if inBody([][2]int{{4, 6}}, spans[:1]) || !inBody([][2]int{{3, 6}}, spans[:1]) || !inBody([][2]int{{9, 12}}, spans[1:]) {
		t.Fatal("cut")
	}
}

// A moved test file answers only with a test the move changed; a reopen, like a Send back, leaves the lines unanswered.
func TestAMovedTestFileAndAReopen(t *testing.T) {
	e := answersEnv(t)
	e.git("reset", "-q", "--hard", "main")
	e.git("mv", "go/x_test.go", "go/y_test.go")
	if err := os.WriteFile(filepath.Join(e.repo, "go/y_test.go"), []byte(strings.Replace(xTests, `t.Log("b2")`, `t.Log("b4")`, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	e.git("add", "go/y_test.go")
	e.commit(1)
	if got := e.handIn(`{"n":1,"test":"TestA"}`); !strings.Contains(got, "test TestA in go/y_test.go is not changed") {
		t.Fatal(got)
	}
	if got := e.handIn(`{"n":1,"test":"TestB"}`); !strings.Contains(got, "is Ready for human") {
		t.Fatal(got)
	}
	if got, _ := db.TaskAnswers(e.d, 1); len(got) != 1 || got[0].File != "go/y_test.go" {
		t.Fatalf("%+v", got)
	}
	exec(t, e.d, `INSERT INTO events(ts, agent, kind, payload) VALUES(9, 'gp', 'reopen_task', '{"task_id": 1}')`)
	if got, _ := db.TaskAnswers(e.d, 1); got != nil {
		t.Fatalf("reopened: %+v", got)
	}
}

// A done that names the landed commit answers with a test that commit changes.
func TestADoneAfterLandingAnswersFromTheLandedCommit(t *testing.T) {
	e := answersEnv(t)
	e.git("checkout", "-q", "main")
	e.git("merge", "-q", "--ff-only", "t1")
	e.git("branch", "-q", "-D", "t1")
	sha := e.git("rev-parse", "main")
	r := e.as(e.worker, "task.done", fmt.Sprintf(`"task":1,"evidence":%q,"repo":%q,"answers":[{"n":1,"test":"TestB"}],`, sha, e.repo))
	if got := errText(r); got != "" {
		t.Fatal(got)
	}
	if got, _ := db.TaskAnswers(e.d, 1); len(got) != 1 || got[0].Sha != sha {
		t.Fatalf("%+v", got)
	}
}
