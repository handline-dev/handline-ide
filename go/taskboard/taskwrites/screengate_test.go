package taskwrites

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/fresheyes"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/attachments"
)

// screenEnv is a worker and its lander in one workspace, with the worker's repo: main holds apps/web/src/a.tsx (100 lines),
// apps/web/test/a.test.tsx and go/a.go, from task knownTask, which the founder OK'd from the worker, and apps/web/src/town/c.tsx, which
// no approved task touched; each task works on a branch of its own.
type screenEnv struct {
	t              *testing.T
	d              *sql.DB
	home, repo     string
	worker, lander string
	checker        string // the screen_check_by agent when a test sets the rule
	as             func(agent, method, params string) map[string]any
	tell           *fakeTeller
	commits        int // how many commits e.git made: each gets its own author date, the key a recorded commit is found by
}

// knownTask is the worker's approved task whose commit seeds the repo: its folders are the ones the worker is known in.
const knownTask = 900

func newScreenEnv(t *testing.T) *screenEnv {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/lander", "gp/checker")
	homes.Store(d, home)
	e := &screenEnv{t: t, d: d, home: home, repo: t.TempDir(), worker: teamtest.Key(t, home, "gp/worker"), lander: teamtest.Key(t, home, "gp/lander"), checker: teamtest.Key(t, home, "gp/checker")}
	teamtest.Set(t, home, "gp/worker", "repo", e.repo)
	gp, _, _ := team.WorkspaceID(d, "gp")
	if err := team.SetRule(d, gp, team.RuleLandBy, e.lander, "p1", 1); err != nil {
		t.Fatal(err)
	}
	e.git("init", "-q", "-b", "main")
	e.write("apps/web/src/a.tsx", 100)
	e.write("apps/web/test/a.test.tsx", 5)
	e.write("go/a.go", 5)
	e.write("apps/web/src/b.ts", 5)
	if err := os.WriteFile(filepath.Join(e.repo, "apps/web/package.json"), []byte(`{"dependencies":{"react":"19"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	e.git("add", "apps/web/package.json")
	e.git("commit", "-q", "-m", "seed")
	e.recordHead(knownTask)
	e.write("apps/web/src/town/c.tsx", 20)
	e.git("commit", "-q", "-m", "seed a folder no approved task touched")
	if err := db.AddReady(d, knownTask, e.worker, e.lander, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.AddVerdict(d, knownTask, "p1", db.VerdictOK, 0); err != nil {
		t.Fatal(err)
	}
	dir := paths.AgentDir(home, "gp/worker")
	for _, name := range []string{"before.png", "after.png"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("\x89PNG\r\n\x1a\n"+name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "eyes.md"), []byte("A first-time user finds the badge at once."), 0o600); err != nil {
		t.Fatal(err)
	}
	e.tell = &fakeTeller{db: d}
	e.as = writesAs(t, d, home, e.tell)
	return e
}

func (e *screenEnv) git(args ...string) string {
	e.t.Helper()
	dated := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--date=") })
	if args[0] == "commit" && !slices.Contains(args, "--amend") && !dated {
		e.commits++
		args = append(args, "--date="+time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(e.commits)*time.Minute).Format(time.RFC3339))
	}
	r := gitrun.Run(e.repo, append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
	if r.RC != 0 {
		e.t.Fatalf("git %v: %s", args, r.Stderr)
	}
	return strings.TrimSpace(r.Stdout)
}

// write writes name with n lines and stages it.
func (e *screenEnv) write(name string, n int) {
	e.t.Helper()
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	p := filepath.Join(e.repo, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		e.t.Fatal(err)
	}
	e.git("add", name)
}

// edit changes lines [from, to) of name to say what, and stages it.
func (e *screenEnv) edit(name string, from, to int, what string) {
	e.t.Helper()
	p := filepath.Join(e.repo, name)
	b, err := os.ReadFile(p)
	if err != nil {
		e.t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i := from; i < to; i++ {
		lines[i] = fmt.Sprintf("line %d %s", i, what)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		e.t.Fatal(err)
	}
	e.git("add", name)
}

// task opens task id, the worker's, on a branch of its own from main.
func (e *screenEnv) task(id int) {
	e.t.Helper()
	execArgs(e.t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, delivered_at) VALUES(?, 'part', ?, 'gp', 1, 100)", id, e.worker)
	e.git("checkout", "-q", "-b", fmt.Sprintf("t%d", id), "main")
}

// commit commits what is staged for task id; the finish reads the branch. Its subject names the task, as past tasks' commits did, for
// the fill of their changes.
func (e *screenEnv) commit(id int) {
	e.t.Helper()
	e.git("commit", "-q", "-m", fmt.Sprintf("part (T%d)", id))
}

// recordHead records the commit at HEAD as task id's change, as its finish would have.
func (e *screenEnv) recordHead(id int) {
	e.t.Helper()
	f := strings.SplitN(e.git("log", "-1", "--format=%H %at %s"), " ", 3)
	n, _ := strconv.ParseInt(f[1], 10, 64)
	cs := []gitrun.AuthoredCommit{{SHA: f[0], Key: gitrun.AuthorKey{Date: n, Email: "t@example.com"}, Subject: f[2]}}
	if err := db.RecordTaskChange(e.d, db.RecordedChange{Task: int64(id), Repo: e.repo, Tip: cs[0].SHA, Commits: cs}, 1); err != nil {
		e.t.Fatal(err)
	}
}

// picSum is the content hash of the worker's picture name.
func (e *screenEnv) picSum(name string) string {
	e.t.Helper()
	b, err := os.ReadFile(filepath.Join(paths.AgentDir(e.home, "gp/worker"), name))
	if err != nil {
		e.t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

// eyesRun records agent's answered run of the fresh-eyes subagent at at, over the worker's pictures names.
func (e *screenEnv) eyesRun(agent string, at int64, names ...string) {
	e.t.Helper()
	var sums []string
	for _, n := range names {
		sums = append(sums, e.picSum(n))
	}
	id := fmt.Sprintf("toolu_%s_%d_%d", agent, at, len(names))
	if err := fresheyes.RecordStart(e.d, agent, "s", id, sums, at); err != nil {
		e.t.Fatal(err)
	}
	if err := fresheyes.RecordAnswer(e.d, agent, id, "A first-time user finds the badge at once."); err != nil {
		e.t.Fatal(err)
	}
}

// What finish hands off with: the record or not.
const (
	withRecord = true
	noRecord   = false
)

// pictures is the handoff params naming the before and after pictures.
func (e *screenEnv) pictures() string {
	dir := paths.AgentDir(e.home, "gp/worker")
	files, _ := json.Marshal([]string{filepath.Join(dir, "before.png"), filepath.Join(dir, "after.png")})
	return fmt.Sprintf(`"files":%s,`, files)
}

// finish is the worker's handoff of task id to the lander: with the record (before and after pictures and the fresh-eyes answer) or
// without; what the daemon said, or its refusal.
func (e *screenEnv) finish(id int, record bool) string {
	e.t.Helper()
	extra := e.pictures()
	if record {
		e.eyesRun(e.worker, 200, "before.png", "after.png")
	}
	r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"built it",%s`, id, e.lander, extra))
	if s := errText(r); s != "" {
		return s
	}
	res, _ := r["result"].(map[string]any)
	return fmt.Sprint(res["said"])
}

// back is the lander's handoff of task id back to the worker, for more work.
func (e *screenEnv) back(id int) {
	e.t.Helper()
	if got := errText(e.as(e.lander, "task.handoff", fmt.Sprintf(`"task":%d,"to":%q,"note":"one more change",`, id, e.worker))); got != "" {
		e.t.Fatal(got)
	}
	execArgs(e.t, e.d, "UPDATE tasks SET delivered_at = 100 WHERE id = ?", id) // the worker's session has it again
}

func (e *screenEnv) review(id int) db.Review {
	e.t.Helper()
	r, err := db.TaskReview(e.d, int64(id))
	if err != nil || r == nil {
		e.t.Fatal(r, err)
	}
	return *r
}

func (e *screenEnv) holder(id int) string {
	e.t.Helper()
	a, err := db.Acting(e.d, int64(id))
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

// A screen change handed to the lander waits for the founder unless it is a fix with its record; his OK holds for the change he OK'd: a
// clean rebase needs nothing, a small change after it with a record goes on by itself, and a large one comes back to him.
func TestAScreenChangeWaitsForAnOKThatHoldsOnlyForTheChangeOKd(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.write("apps/web/src/new.tsx", 3)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "is Ready for human") || !strings.Contains(got, "a new file, apps/web/src/new.tsx") {
		t.Fatalf("a new screen file: %q", got)
	}
	r := e.review(1)
	if !r.Ready || r.Content == "" || r.Tip != e.git("rev-parse", "t1") || e.holder(1) != "p1" {
		t.Fatalf("%+v", r)
	}
	if got := errText(e.as("", "task.ok", `"task":1,`)); got != "" {
		t.Fatal(got)
	}
	if r := e.review(1); !r.OK || r.Auto || r.Judged != r.Content || e.holder(1) != e.lander {
		t.Fatalf("the founder's OK: %+v, held by %s", r, e.holder(1))
	}

	// main moves on and the branch is rebased with no line of it changed: the OK holds, and it goes as a plain handoff that says so, with
	// no new verdict; the files it carries are kept on the handoff.
	e.back(1)
	e.git("checkout", "-q", "main")
	e.edit("go/a.go", 0, 1, "elsewhere")
	e.git("commit", "-q", "-m", "elsewhere")
	e.git("checkout", "-q", "t1")
	e.git("rebase", "-q", "main")
	held := "T1's change already has the owner's OK (content " + shortID(r.Content) + " at " + shortID(r.Tip) + "): it goes to "
	if got := e.finish(1, withRecord); !strings.HasPrefix(got, held) || e.holder(1) != e.lander {
		t.Fatalf("a clean rebase with files: %q", got)
	}
	if n := e.verdicts(1); n != 1 {
		t.Fatalf("%d verdicts", n)
	}
	if n := count(t, e.d, "SELECT json_array_length(payload, '$.files') FROM events WHERE kind = 'task_handoff' ORDER BY id DESC LIMIT 1"); n != 2 {
		t.Fatalf("the handoff keeps %d files", n)
	}
	e.back(1)
	if got := e.finish(1, noRecord); !strings.HasPrefix(got, held) {
		t.Fatalf("a clean rebase: %q", got)
	}

	// A small review fix over the OK'd change, with no record or with one: an automatic OK naming the fix and the new content.
	e.back(1)
	e.edit("apps/web/src/a.tsx", 10, 13, "spacing")
	e.commit(1)
	if got := e.finish(1, noRecord); !strings.Contains(got, "with an automatic approval (a fix to a screen, 6 lines of at most 150 over the OK at "+shortID(r.Tip)) {
		t.Fatalf("a fix with no record: %q", got)
	}
	e.back(1)
	e.edit("apps/web/src/a.tsx", 20, 21, "color")
	e.commit(1)
	// The next fix is judged over the founder's OK again, the automatic one skipped: the lines of both fixes count.
	if got := e.finish(1, withRecord); !strings.Contains(got, "with an automatic approval (a fix to a screen, 8 lines of at most 150 over the OK at "+shortID(r.Tip)) {
		t.Fatalf("a small fix with its record: %q", got)
	}
	r = e.review(1)
	if !r.OK || !r.Auto || r.Judged == "" || r.Judged != r.Content || r.Tip != e.git("rev-parse", "t1") || e.holder(1) != e.lander {
		t.Fatalf("the automatic OK: %+v", r)
	}
	var why, fresh, request string
	if err := e.d.QueryRow("SELECT json_extract(payload, '$.why') FROM events WHERE kind = 'task_verdict' ORDER BY id DESC LIMIT 1").Scan(&why); err != nil || why != "fix" {
		t.Fatalf("the verdict names %q (%v)", why, err)
	}
	if err := e.d.QueryRow("SELECT json_extract(payload, '$.fresh_eyes'), COALESCE(json_extract(payload, '$.request'), '') FROM events "+
		"WHERE kind = 'task_ready' ORDER BY id DESC LIMIT 1").Scan(&fresh, &request); err != nil || fresh != "A first-time user finds the badge at once." {
		t.Fatalf("the Ready keeps the answer verbatim: %q (%v)", fresh, err)
	}

	// A large change after that comes back to the founder.
	e.back(1)
	e.edit("apps/web/src/a.tsx", 0, 100, "redone")
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "is Ready for human") || !strings.Contains(got, "over the 150 of a fix") {
		t.Fatalf("a large change after the OK: %q", got)
	}
	if !e.review(1).Ready {
		t.Fatal("not Ready")
	}
}

// Only edits of existing non-test screen files within the limit are a fix; work with no screen file is not held for the screen gate.
func TestOnlyASmallEditOfExistingScreenFilesIsAFix(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/test/a.test.tsx", 0, 1, "kept")
	e.commit(1)
	if got := e.finish(1, withRecord); !strings.Contains(got, "a test file, apps/web/test/a.test.tsx") {
		t.Fatalf("a test-only change: %q", got)
	}
	e.task(2)
	e.edit("apps/web/src/a.tsx", 0, 76, "wider")
	e.commit(2)
	if got := e.finish(2, withRecord); !strings.Contains(got, "152 lines, over the 150 of a fix") {
		t.Fatalf("over the limit: %q", got)
	}
	e.task(3)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(3)
	if got := e.finish(3, noRecord); !strings.HasPrefix(got, "T3 handed to") {
		t.Fatalf("daemon work: %q", got)
	}
	e.task(4)
	e.edit("apps/web/src/a.tsx", 30, 31, "tidy")
	e.edit("go/a.go", 2, 3, "too")
	e.commit(4)
	if got := e.finish(4, withRecord); !strings.Contains(got, "a file outside the screens, go/a.go") {
		t.Fatalf("screen and daemon work: %q", got)
	}
	e.task(5) // script in a React package is screen work, so a small edit of it is a fix
	e.edit("apps/web/src/b.ts", 0, 1, "tidy")
	e.commit(5)
	if got := e.finish(5, withRecord); strings.Contains(got, "outside the screens") || strings.Contains(got, "refused") {
		t.Fatalf("a .ts fix in a React package: %q", got)
	}
}

// A task with the founder's turn open is not handed to the lander at all.
func TestAHandoffToTheLanderWaitsForAnOpenFounderTurn(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "daemon")
	e.commit(1)
	if got := errText(e.as(e.worker, "task.comment.add", `"task":1,"text":"merge now or after the release?","turn":"p1",`)); got != "" {
		t.Fatal(got)
	}
	if got := e.finish(1, noRecord); !strings.Contains(got, "has human's turn open") {
		t.Fatalf("%q", got)
	}
}

// A finish with no task number anywhere (no commit subject, no branch name names it) records the change of the branch checked out in the
// worker's worktree, and its Ready is bound to that change; a finish from another branch names the change with branch.
func TestAFinishWithNoTaskNumberRecordsItsBranch(t *testing.T) {
	e := newScreenEnv(t)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 1, ?)", e.worker, "r1::"+e.repo)
	e.rule(team.RuleLandCheck, "hl land check")
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'badge', ?, 'gp', 1)", e.worker)
	e.git("checkout", "-q", "-b", "worker-badge", "main")
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.git("commit", "-q", "-m", "badge")
	tip := e.git("rev-parse", "HEAD")
	if got := e.finish(2, noRecord); !strings.Contains(got, "is Ready for human") {
		t.Fatalf("%q", got)
	}
	ch, err := db.TaskChangeOf(e.d, 2)
	if err != nil || ch == nil || ch.Branch != "worker-badge" || ch.Tip != tip || ch.Repo != e.repo || len(ch.Commits) != 1 || ch.Commits[0].SHA != tip || ch.Commits[0].Subject != "badge" {
		t.Fatalf("the change recorded: %+v %v", ch, err)
	}
	if r := e.review(2); r.Content != ch.Content || r.Tip != tip {
		t.Fatalf("the Ready's change: %+v, recorded %+v", r, ch)
	}

	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'more', ?, 'gp', 1)", e.worker)
	e.git("checkout", "-q", "-b", "worker-more", "main")
	e.edit("go/a.go", 0, 1, "more")
	e.git("commit", "-q", "-m", "more")
	more := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "--detach", "main")
	if got := e.finish(3, noRecord); !strings.Contains(got, "the detached head in "+e.repo+": it holds no commits of T3 off the default branch, and none is recorded") {
		t.Fatalf("work left on a branch the finish does not read: %q", got)
	}
	if got := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":3,"to":%q,"note":"built it","branch":"no-such",`, e.lander)); !strings.Contains(errText(got), "no branch no-such") {
		t.Fatalf("a branch that does not exist: %v", got)
	}
	if got := errText(e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":3,"to":%q,"note":"built it","branch":"worker-more",`, e.lander))); got != "" {
		t.Fatal(got)
	}
	if ch, err := db.TaskChangeOf(e.d, 3); err != nil || ch == nil || ch.Branch != "worker-more" || ch.Tip != more {
		t.Fatalf("the branch named: %+v %v", ch, err)
	}
}

// A finish of screen work with fewer than two pictures is refused; two pass.
func TestAScreenFinishNeedsTwoPictures(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	dir := paths.AgentDir(e.home, "gp/worker")
	one, _ := json.Marshal([]string{filepath.Join(dir, "before.png")})
	for _, files := range []string{"", fmt.Sprintf(`"files":%s,`, one)} {
		r := e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built it",%s`, e.lander, files))
		if got := errText(r); !strings.Contains(got, "screen work needs a before and an after picture of the whole screen") {
			t.Fatalf("files %q: %q", files, got)
		}
	}
	if got := e.finish(1, noRecord); strings.Contains(got, "screen work needs") {
		t.Fatalf("two pictures: %q", got)
	}
}

// A finish of screen work that draws nothing says so with no_screen in place of pictures: it is never an automatic approval, the Ready
// keeps the line, and the line with pictures is refused.
func TestAScreenFinishThatDrawsNothingGivesItsReasonInPlaceOfPictures(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.commit(1)
	handoff := func(extra string) map[string]any {
		return e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":1,"to":%q,"note":"built it",%s`, e.lander, extra))
	}
	if got := errText(handoff("")); !strings.Contains(got, "screen work needs a before and an after picture") || !strings.Contains(got, "--no-screen") {
		t.Fatalf("neither pictures nor the line: %q", got)
	}
	if got := errText(handoff(`"no_screen":"a\nb",`)); !strings.Contains(got, "no_screen is one line") {
		t.Fatalf("a line break: %q", got)
	}
	e.eyesRun(e.worker, 200, "before.png", "after.png")
	if got := errText(handoff(`"no_screen":"the update compare draws nothing",` + e.pictures())); !strings.Contains(got, "give the pictures or the line, not both") {
		t.Fatalf("the line with pictures: %q", got)
	}
	if got := errText(handoff(`"no_screen":"the update compare draws nothing",`)); got != "" {
		t.Fatal(got)
	}
	r := e.review(1)
	if !r.Ready || r.OK || r.Auto || r.NoScreen != "the update compare draws nothing" {
		t.Fatalf("Ready for the founder with the line, no automatic approval: %+v", r)
	}
}

// A fresh-eyes record is the agent's own run of the subagent, after the task was delivered, over every picture the finish attaches: another
// picture, an earlier run, another agent's run, or no run is none.
func TestAFreshEyesRecordIsTheAgentsOwnRunOverTheAttachedPictures(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	dir := paths.AgentDir(e.home, "gp/worker")
	store := attachments.New(e.home)
	const asAgent = false
	files, err := store.AddFiles(e.d, e.home, e.worker, asAgent, []string{filepath.Join(dir, "before.png"), filepath.Join(dir, "after.png")})
	if err != nil {
		t.Fatal(err)
	}
	got := func() string {
		a, err := freshAnswer(e.d, store, e.worker, 1, files)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	if got() != "" {
		t.Fatal("no run is a record")
	}
	e.eyesRun("gp/other", 200, "before.png", "after.png")
	if got() != "" {
		t.Fatal("another agent's run is a record")
	}
	e.eyesRun(e.worker, 50, "before.png", "after.png")
	if got() != "" {
		t.Fatal("a run before the task was delivered is a record")
	}
	e.eyesRun(e.worker, 200, "before.png")
	if got() != "" {
		t.Fatal("a run over one of the two pictures is a record")
	}
	e.eyesRun(e.worker, 201, "before.png", "eyes.md")
	if got() != "" {
		t.Fatal("a run over other pictures is a record")
	}
	e.eyesRun(e.worker, 202, "before.png", "after.png")
	if got() == "" {
		t.Fatal("a run of the agent's own over both pictures after delivery is no record")
	}
}

// A handoff to an agent that is not the land_by agent records no change, but keeps the branch and the tip of the task's own work on it,
// so the folder on that branch is known to the task when it lands.
func TestAHandoffToAnotherAgentKeepsTheTipOfTheBranch(t *testing.T) {
	e := newScreenEnv(t)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'IDLE', 1, ?)", e.worker, "r1::"+e.repo)
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'badge', ?, 'gp', 1)", e.worker)
	e.git("checkout", "-q", "-b", "reused-branch", "main")
	e.edit("apps/web/src/a.tsx", 0, 2, "badge")
	e.git("commit", "-q", "-m", "badge")
	tip := e.git("rev-parse", "HEAD")
	if got := errText(e.as(e.worker, "task.handoff", fmt.Sprintf(`"task":2,"to":%q,"note":"partly done",`, e.checker))); got != "" {
		t.Fatal(got)
	}
	var branch, kept string
	if err := e.d.QueryRow("SELECT branch, tip FROM task_branches WHERE task_id = 2").Scan(&branch, &kept); err != nil || branch != "reused-branch" || kept != tip {
		t.Fatalf("the branch kept: %q %q %v", branch, kept, err)
	}
	if ch, err := db.TaskChangeOf(e.d, 2); err != nil || ch != nil {
		t.Fatalf("no change is recorded for a handoff that is no finish: %+v %v", ch, err)
	}
}
