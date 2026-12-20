package landok

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
)

// repoEnv is a repo whose main holds apps/web/src/a.tsx and go/a.go, and a database to keep Readies and verdicts in.
type repoEnv struct {
	t       *testing.T
	d       *sql.DB
	repo    string
	commits int // how many commits commit made: each gets its own author date, the key a recorded commit is found by
}

func newRepoEnv(t *testing.T) *repoEnv {
	e := &repoEnv{t: t, d: teamtest.DB(t, t.TempDir()), repo: t.TempDir()}
	e.git("init", "-q", "-b", "main")
	e.write("apps/web/src/a.tsx", "a\nb\nc\n")
	e.write("go/a.go", "package a\n")
	e.commit("seed")
	return e
}

// gitIdent is who the test's commits are by.
var gitIdent = []string{"-c", "user.name=t", "-c", "user.email=t@example.com"}

func (e *repoEnv) git(args ...string) string {
	e.t.Helper()
	r := gitrun.Run(e.repo, append(gitIdent, args...)...)
	if r.RC != 0 {
		e.t.Fatalf("git %v: %s", args, r.Stderr)
	}
	return strings.TrimSpace(r.Stdout)
}

func (e *repoEnv) write(name, body string) {
	e.t.Helper()
	p := filepath.Join(e.repo, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
	e.git("add", name)
}

// firstParentOnly asks Commits for the commits on the first-parent line alone.
const firstParentOnly = false

// commit commits what is staged and is its sha. A subject ending in "(T<n>, ...)" is the commit of those tasks: the suffix is left out of
// the commit, and the commit is recorded in their changes, as their finish records it, so a task is found by the record alone.
func (e *repoEnv) commit(subject string) string {
	e.t.Helper()
	text, tasks := subject, gitrun.NamedTasks(subject)
	if len(tasks) > 0 {
		text = strings.TrimSpace(subject[:strings.LastIndex(subject, "(")])
	}
	e.commits++
	e.git("commit", "-q", "-m", text, "--date="+time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(e.commits)*time.Minute).Format(time.RFC3339))
	sha := e.git("rev-parse", "HEAD")
	if len(tasks) == 0 {
		return sha
	}
	cs, err := gitrun.Commits(e.repo, sha+"^", sha, firstParentOnly)
	if err != nil || len(cs) != 1 {
		e.t.Fatalf("%+v %v", cs, err)
	}
	for _, tid := range tasks {
		if _, err := e.d.Exec("INSERT INTO task_change_commits(task_id, sha, author_date, author_email, subject) VALUES(?, ?, ?, ?, ?)",
			tid, sha, cs[0].Key.Date, cs[0].Key.Email, text); err != nil {
			e.t.Fatal(err)
		}
	}
	return sha
}

// ok records a Ready of task tid for the change base..tip and the founder's OK of it.
func (e *repoEnv) ok(tid int64, base, tip string) {
	e.t.Helper()
	ch, err := gitrun.ChangeBetween(e.repo, base, tip)
	if err != nil {
		e.t.Fatal(err)
	}
	more := []db.KV{{K: "content", V: ch.ID}, {K: "tip", V: ch.Tip}}
	if err := db.AddReady(e.d, tid, "a1", "a2", 0, more...); err != nil {
		e.t.Fatal(err)
	}
	if err := db.AddVerdict(e.d, tid, "p1", db.VerdictOK, 0, more...); err != nil {
		e.t.Fatal(err)
	}
}

// autoOK records the automatic OK the handoff gate writes over task tid's OK for a fix, the change base..tip.
func (e *repoEnv) autoOK(tid int64, base, tip string) {
	e.t.Helper()
	ch, err := gitrun.ChangeBetween(e.repo, base, tip)
	if err != nil {
		e.t.Fatal(err)
	}
	more := []db.KV{{K: "content", V: ch.ID}, {K: "tip", V: ch.Tip}}
	if err := db.AddReady(e.d, tid, "a1", "a2", 0, more...); err != nil {
		e.t.Fatal(err)
	}
	if err := db.AddVerdict(e.d, tid, db.AutoVerdictBy, db.VerdictOK, 0, more...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *repoEnv) find(base, tip string) []string {
	e.t.Helper()
	found, err := Find(e.d, e.repo, base, tip)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, u := range found {
		out = append(out, fmt.Sprint(u.Tasks))
	}
	return out
}

func TestScreenWorkWithNoOKIsFoundAndNamedByItsRecordedChange(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	e.commit("go only (T7)")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	tip := e.commit("the badge (T8)")
	if got := e.find(base, tip); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want the screen commit of T8 alone", got)
	}
}

func TestAnOKForTheContentLetsItLandAndARedoTakesItBack(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.commit("the badge (T8)")
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	tip := e.commit("its data (T8)")
	e.ok(8, base, tip)
	if got := e.find(base, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the OK holds for the two commits as one change", got)
	}
	if err := db.AddVerdict(e.d, 8, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	if got := e.find(base, tip); len(got) != 1 {
		t.Fatalf("found %v, want the change again once the founder sent it back", got)
	}
}

func TestARebaseOntoANewerMainKeepsTheOK(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.ok(8, base, e.commit("the badge (T8)"))
	e.git("checkout", "-q", "main")
	e.write("go/b.go", "package a\n")
	main := e.commit("other work (T9)")
	e.git("checkout", "-q", "work")
	e.git("rebase", "-q", "main")
	tip := e.git("rev-parse", "HEAD")
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the rebase moved no line of the change", got)
	}
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	e.write("apps/web/src/a_test.tsx", "t\n")
	tip = e.commit("a fix of its own outside the screens (T8)")
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: no screen line moved", got)
	}
	e.write("apps/web/src/a.tsx", "a\nB\nC\n")
	tip = e.commit("one more line (T8)")
	if got := e.find(main, tip); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want T8: a fix over the OK passes only by the automatic OK the handoff writes", got)
	}
	e.autoOK(8, main, tip)
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the fix has its automatic OK", got)
	}
	e.write("apps/web/src/n.tsx", "n\n")
	tip = e.commit("a new screen (T8)")
	if got := e.find(main, tip); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want the change past the OK", got)
	}
}

// The lander's own rebase onto a main that edited a line beside the change gives a new content id; the OK still holds unless the change's
// own lines moved or the founder sent it back since.
func TestARebaseOntoAMainThatEditedAContextLineKeepsTheOK(t *testing.T) {
	e := newRepoEnv(t)
	e.write("apps/web/src/a.tsx", "1\n2\n3\na\nb\nc\n")
	base := e.commit("longer")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "1\n2\n3\na\nB\nc\n")
	oked := e.commit("the badge (T8)")
	e.ok(8, base, oked)
	e.git("checkout", "-q", "main")
	e.write("apps/web/src/a.tsx", "1\n2\nthree\na\nb\nc\n")
	main := e.commit("other work (T9)")
	e.git("checkout", "-q", "work")
	e.git("rebase", "-q", "main")
	tip := e.git("rev-parse", "HEAD")
	ch, _ := gitrun.ChangeBetween(e.repo, main, tip)
	if held, err := db.OKFor(e.d, ch.ID); err != nil || ch.ID == "" || held != 0 {
		t.Fatalf("content %q holds an OK by its id (%v); the case needs a new id", ch.ID, err)
	}
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the rebase moved only main's line", got)
	}
	e.write("apps/web/src/n.tsx", "n\n")
	e.git("commit", "-q", "--amend", "--no-edit")
	if got := e.find(main, e.git("rev-parse", "HEAD")); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want T8: a new screen file came with the rebase", got)
	}
	if err := db.AddVerdict(e.d, 8, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	if got := e.find(main, tip); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want T8 once the founder sent it back", got)
	}
}

func TestOnlyScreenWorkNeedsAnOK(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	tip := e.commit("go only (T7)")
	if got := e.find(base, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing for a change with no screen work", got)
	}
}

func TestTheReadyAtTheCommitNamesTheTask(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	tip := e.commit("the badge, no task named")
	if err := db.AddReady(e.d, 12, "a1", "a2", 0, db.KV{K: "content", V: "x"}, db.KV{K: "tip", V: tip}); err != nil {
		t.Fatal(err)
	}
	if got := e.find(base, tip); len(got) != 1 || got[0] != "[12]" {
		t.Fatalf("found %v, want T12 by its Ready", got)
	}
}

func TestCheckRefusesAPushOfScreenWorkWithNoOKAndLetsARebasedOKdOneThrough(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/lander")
	e := &repoEnv{t: t, d: d, repo: t.TempDir()}
	e.git("init", "-q", "-b", "main")
	e.write("apps/web/src/a.tsx", "a\nb\nc\n")
	base := e.commit("seed")
	lander := teamtest.Key(t, home, "gp/lander")
	teamtest.Set(t, home, "gp/lander", "repo", e.repo)
	gate(t, d, "gp")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	tip := e.commit("the badge (T8)")
	ok, why, err := Check(d, home, lander, tip)
	if err != nil || ok || !strings.Contains(why, "T8") || !strings.Contains(why, "no OK") || !strings.HasSuffix(why, "\n"+Next("main")) {
		t.Fatalf("Check = %v %q, %v; want a refusal naming T8", ok, why, err)
	}
	e.ok(8, base, tip)
	e.git("checkout", "-q", "main")
	e.write("go/b.go", "package a\n")
	e.commit("other work (T9)")
	e.git("checkout", "-q", "work")
	e.git("rebase", "-q", "main")
	if ok, why, err := Check(d, home, lander, e.git("rev-parse", "HEAD")); err != nil || !ok || why != "" {
		t.Fatalf("Check after the rebase = %v %q, %v; want it let through", ok, why, err)
	}
}

func gate(t *testing.T, d *sql.DB, ws string) {
	t.Helper()
	id, _, err := team.WorkspaceID(d, ws)
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(d, id, team.RuleLandCheck, Command, "p1", 1); err != nil {
		t.Fatal(err)
	}
}

// A workspace whose land_check does not run the check has no land gate: its push passes, says so, and no repo is read.
func TestCheckPassesAWorkspaceWithNoLandGate(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "harbor", "harbor/dev")
	dev := teamtest.Key(t, home, "harbor/dev")
	id, _, err := team.WorkspaceID(d, "harbor")
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetRule(d, id, team.RuleLandCheck, "make check", "p1", 1); err != nil {
		t.Fatal(err)
	}
	ok, why, err := Check(d, home, dev, "deadbeef")
	want := "harbor has no land gate: its land_check does not run hl land check, so no push there waits for an OK"
	if err != nil || !ok || why != want {
		t.Fatalf("Check = %v %q, %v; want ok with %q", ok, why, err, want)
	}
}

func TestAMergeIsJudgedAsOneChange(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "side")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.commit("the badge (T8)")
	e.git("checkout", "-q", "main")
	e.git("merge", "-q", "--no-ff", "-m", "merge side", "side")
	tip := e.git("rev-parse", "HEAD")
	if got := e.find(base, tip); len(got) != 1 || got[0] != "[8]" {
		t.Fatalf("found %v, want the merged screen work", got)
	}
}

// Two tasks' OK'd branches rebased onto a newer main and stacked in one push, no commit subject naming a task, pass on their OKs by
// the changes recorded for them; a third task's screen commit on top with no OK is refused and named by its recorded change.
func TestRebasedCommitsOfTwoTasksPassOnTheirOKsByTheRecordAlone(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "one")
	e.write("apps/web/src/b.tsx", "b\n")
	e.commit("the list (T1)")
	e.write("apps/web/src/b.tsx", "b\nB\n")
	e.ok(1, base, e.commit("its rows (T1)"))
	e.git("checkout", "-q", "-b", "two", base)
	e.write("apps/web/src/c.tsx", "c\n")
	e.ok(2, base, e.commit("the card (T2)"))
	e.git("checkout", "-q", "main")
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	main := e.commit("other work")
	e.git("checkout", "-q", "one")
	e.git("rebase", "-q", "main")
	e.git("checkout", "-q", "two")
	e.git("rebase", "-q", "one")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	tip := e.commit("the badge (T3)")
	for _, c := range []string{main, tip} {
		if subject := e.git("log", "--format=%s", main+".."+c); strings.Contains(subject, "(T") {
			t.Fatalf("a subject names a task: %q", subject)
		}
	}
	if got := e.find(main, e.git("rev-parse", "HEAD~1")); len(got) != 0 {
		t.Fatalf("found %v, want nothing: both tasks' rebased commits keep their OKs", got)
	}
	if got := e.find(main, tip); len(got) != 1 || got[0] != "[3]" {
		t.Fatalf("found %v, want the badge alone, named T3 by its recorded change", got)
	}
}

func TestTwoOKdBranchesMergedInOneLookPass(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "one")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.ok(1, base, e.commit("the badge (T1)"))
	e.git("checkout", "-q", "-b", "two", base)
	e.write("apps/web/src/b.tsx", "b\n")
	e.ok(2, base, e.commit("the list (T2)"))
	e.git("checkout", "-q", "main")
	e.git("merge", "-q", "--no-ff", "-m", "merge one", "one")
	e.git("merge", "-q", "--no-ff", "-m", "merge two", "two")
	if got := e.find(base, e.git("rev-parse", "HEAD")); len(got) != 0 {
		t.Fatalf("found %v, want nothing: each merge brings a change with its OK", got)
	}
}

// A push of only the tip of a two-commit OK'd branch is refused as part of that change, naming the whole branch; both commits pass.
func TestThePartOfAnOKdChangeIsRefusedAsAPart(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/b.tsx", "b\n")
	first := e.commit("the list (T8)")
	e.write("apps/web/src/d.tsx", "d\n")
	tip := e.commit("the badge (T8)")
	e.ok(8, base, tip)
	e.git("checkout", "-q", "main")
	e.git("cherry-pick", tip)
	found, err := Find(e.d, e.repo, base, e.git("rev-parse", "HEAD"))
	if err != nil || len(found) != 1 {
		t.Fatalf("Find = %v, %v; want the tip alone", found, err)
	}
	want := "lands 1 of the 2 commits its OK was given for: land the branch whole, " + short(base) + ".." + short(tip)
	if got := found[0].Line(); !strings.HasPrefix(got, "T8 (") || !strings.HasSuffix(got, want) {
		t.Fatalf("Line = %q, want T8 ... %q", got, want)
	}
	found, err = Find(e.d, e.repo, base, first)
	if err != nil || len(found) != 1 || found[0].Part == nil || found[0].Part.Carried != 1 {
		t.Fatalf("Find = %v, %v; want the first commit by its own sha as a part", found, err)
	}
	e.git("checkout", "-q", "-B", "pick", base)
	e.git("cherry-pick", first)
	e.write("apps/web/src/c.tsx", "c\n")
	found, err = Find(e.d, e.repo, base, e.commit("other screen work (T8)"))
	if err != nil || len(found) != 2 || found[0].Part == nil || found[1].Part != nil {
		t.Fatalf("Find = %v, %v; want the picked commit as a part and the work outside the OK'd change as new work", found, err)
	}
	e.git("checkout", "-q", "-B", "pick", base)
	e.git("cherry-pick", tip)
	e.write("go/a.go", "package a\n\nvar x = 1\n")
	e.commit("between")
	e.git("cherry-pick", first)
	if got := e.find(base, e.git("rev-parse", "HEAD")); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the push holds all of the OK'd screen work, split by a commit outside the screens", got)
	}
	e.git("checkout", "-q", "-B", "pick", base)
	e.git("cherry-pick", first, tip)
	if got := e.find(base, e.git("rev-parse", "HEAD")); len(got) != 0 {
		t.Fatalf("found %v, want nothing: both commits are the OK'd change", got)
	}
	e.write("apps/web/src/e.tsx", "e\n")
	e.commit("a follow-up (T8)")
	if found, err = Find(e.d, e.repo, base, e.git("rev-parse", "HEAD")); err != nil || len(found) != 1 || found[0].Part != nil {
		t.Fatalf("Find = %v, %v; want the follow-up refused as new work, not as a part", found, err)
	}
}

// A refusal of only parts of OK'd changes asks for no new OK.
func TestCheckSendsNoPartBackToItsAuthor(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/lander")
	e := &repoEnv{t: t, d: d, repo: t.TempDir()}
	e.git("init", "-q", "-b", "main")
	e.write("apps/web/src/a.tsx", "a\nb\nc\n")
	base := e.commit("seed")
	lander := teamtest.Key(t, home, "gp/lander")
	teamtest.Set(t, home, "gp/lander", "repo", e.repo)
	gate(t, d, "gp")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/b.tsx", "b\n")
	e.commit("the list (T8)")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	tip := e.commit("the badge (T8)")
	e.ok(8, base, tip)
	e.git("checkout", "-q", "-b", "pick", base)
	e.git("cherry-pick", tip)
	ok, why, err := Check(d, home, lander, e.git("rev-parse", "HEAD"))
	if err != nil || ok || !strings.Contains(why, "lands 1 of the 2 commits") || strings.Contains(why, "hand the task back") {
		t.Fatalf("Check = %v %q, %v; want the part named and no hand-back", ok, why, err)
	}
}

// What a file is makes it screen work, whatever its top folder is called; a change of only deletions is none.
func TestScreenWorkIsToldByTheFileNotItsFolder(t *testing.T) {
	plain := func(string) bool { return false }
	one := func(p string, status byte) gitrun.Change {
		return gitrun.Change{Files: []gitrun.ChangedFile{{Path: p, Status: status}}}
	}
	for _, p := range []string{"contract/App.tsx", "app/migrations/Banner.tsx"} {
		if !Screen(one(p, 'M'), plain) || Screen(one(p, 'D'), plain) {
			t.Errorf("%s: changed %v, deleted %v", p, Screen(one(p, 'M'), plain), Screen(one(p, 'D'), plain))
		}
	}
	if Screen(one("contract/Token.sol", 'M'), plain) {
		t.Error("a contract's source is screen work")
	}
}

// Script in a UI package is screen work as the package.json at the change's tip reads, wherever the worktree stands.
func TestScriptIsScreenWorkByItsPackageAtTheTip(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.write("apps/web/package.json", `{"dependencies":{"react":"19"}}`)
	e.write("apps/web/src/town.ts", "x\n")
	tip := e.commit("town (T1)")
	e.git("checkout", "-q", base)
	if got := e.find(base, tip); len(got) != 1 {
		t.Fatalf("a .ts in a React package at the tip: %v", got)
	}
	e.write("packages/fake/package.json", `{"dependencies":{"zod":"3"}}`)
	e.write("packages/fake/src/f.ts", "x\n")
	plain := e.commit("fake (T2)")
	if got := e.find(base, plain); len(got) != 0 {
		t.Fatalf("a .ts in a package with no UI: %v", got)
	}
}

// An OK'd change longer than MaxCommits, rebased onto a newer main, is held both where the handoff gate asks (Holds) and at the push.
func TestALongOKdChangeHoldsAtTheHandoffAndAtThePush(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "work")
	for n := range 25 {
		e.write(fmt.Sprintf("apps/web/src/c%d.tsx", n), fmt.Sprintf("%d\n", n))
		e.commit(fmt.Sprintf("step %d (T8)", n))
	}
	e.write("apps/web/src/last.tsx", "x\n")
	oked := e.commit("a fix that names no task")
	e.ok(8, base, oked)
	e.git("checkout", "-q", "main")
	e.write("go/b.go", "package a\n")
	main := e.commit("other work (T9)")
	e.git("checkout", "-q", "work")
	e.git("rebase", "-q", "main")
	tip := e.git("rev-parse", "HEAD")
	ch, err := gitrun.ChangeBetween(e.repo, main, tip)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := Holds(e.d, e.repo, 8, ch); err != nil || !h.Holds {
		t.Fatalf("Holds = %+v, %v; want the OK held at the handoff", h, err)
	}
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the push lands the change the handoff held", got)
	}
	e.write("apps/web/src/more.tsx", "x\n")
	more := e.commit("more (T8)")
	if got := e.find(main, more); len(got) == 0 {
		t.Fatal("a screen commit past the OK'd change lands with no OK for it")
	}
}

// A rebase that merges the change's import line with main's and re-indents its block under main's new row keeps the OK as a fix over
// it, with no record, and the push check passes the push by the automatic OK the handoff writes for it.
func TestARebaseThatMergesAnImportAndReindentsABlockKeepsTheOK(t *testing.T) {
	e := newRepoEnv(t)
	e.write("apps/web/src/s.tsx", "import { A } from \"x\"\n<List>\n</List>\n")
	base := e.commit("the list")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/s.tsx", "import { A, B } from \"x\"\n<List>\n<B one />\n<B two />\n</List>\n")
	e.ok(8, base, e.commit("the rows (T8)"))
	e.git("checkout", "-q", "main")
	e.write("apps/web/src/s.tsx", "import { A, C } from \"x\"\n<List>\n<Saved>\n</Saved>\n</List>\n")
	main := e.commit("the saved row (T9)")
	e.git("checkout", "-q", "-B", "work", main)
	e.write("apps/web/src/s.tsx", "import { A, B, C } from \"x\"\n<List>\n<Saved>\n  <B one />\n  <B two />\n</Saved>\n</List>\n")
	tip := e.commit("the rows (T8)")
	ch, err := gitrun.ChangeBetween(e.repo, main, tip)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := Holds(e.d, e.repo, 8, ch); err != nil || !h.Holds || h.Rebased || h.Lines == 0 {
		t.Fatalf("Holds = %+v, %v; want a fix over the OK", h, err)
	}
	e.autoOK(8, main, tip)
	if got := e.find(main, tip); len(got) != 0 {
		t.Fatalf("found %v, want nothing: the push lands what the handoff held", got)
	}
}

// Over the OK only screen lines count: a generated screen file does not, a fix is at most FixLines lines, and over an automatic OK a fix
// does not hold, so fixes do not pile up past what the owner saw.
func TestOnlyScreenLinesOverTheOKCountUpToAFix(t *testing.T) {
	lines := func(n int, word string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "%s %d\n", word, i)
		}
		return b.String()
	}
	// edited is big.tsx with its first n lines rewritten: 2n lines changed.
	edited := func(n int) string {
		var b strings.Builder
		for i := range 100 {
			word := "old"
			if i < n {
				word = "new"
			}
			fmt.Fprintf(&b, "%s %d\n", word, i)
		}
		return b.String()
	}
	for _, c := range []struct {
		name       string
		auto       bool
		files      map[string]string
		holds, fix bool
		wantLines  int
	}{
		{"a generated screen file", false, map[string]string{"apps/web/src/gen/g.tsx": lines(200, "new")}, true, false, 0},
		{"75 lines changed both ways", false, map[string]string{"apps/web/src/big.tsx": edited(75)}, true, true, 150},
		{"76 lines changed both ways", false, map[string]string{"apps/web/src/big.tsx": edited(76)}, false, false, 0},
		{"a fix over an automatic OK", true, map[string]string{"apps/web/src/big.tsx": edited(1)}, false, true, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newRepoEnv(t)
			e.write(".gitattributes", "apps/web/src/gen/* linguist-generated\n")
			e.write("apps/web/src/gen/g.tsx", lines(200, "old"))
			e.write("apps/web/src/big.tsx", lines(100, "old"))
			base := e.commit("more")
			e.git("checkout", "-q", "-b", "work")
			e.write("apps/web/src/a.tsx", "a\nB\nc\n")
			oked := e.commit("the badge (T8)")
			if c.auto {
				e.autoOK(8, base, oked)
			} else {
				e.ok(8, base, oked)
			}
			for name, body := range c.files {
				e.write(name, body)
			}
			ch, err := gitrun.ChangeBetween(e.repo, base, e.commit("more (T8)"))
			if err != nil {
				t.Fatal(err)
			}
			h, err := Holds(e.d, e.repo, 8, ch)
			if err != nil || h.Holds != c.holds || h.Fix != c.fix || c.fix && h.Lines != c.wantLines {
				t.Fatalf("Holds = %+v, %v", h, err)
			}
		})
	}
}

// Each later version is judged over the owner's own OK, the automatic OKs written over it skipped: successive small fixes, each on a
// rebase onto a newer main, all hold while their screen lines since his look stay within FixLines, and asks again past it.
func TestFixesHoldOverTheOwnersOKUntilTheirTotalPassesAFix(t *testing.T) {
	// edited is big.tsx with its first n lines rewritten: 2n lines changed over the owner's OK.
	edited := func(n int) string {
		var b strings.Builder
		for i := range 100 {
			word := "old"
			if i < n {
				word = "new"
			}
			fmt.Fprintf(&b, "%s %d\n", word, i)
		}
		return b.String()
	}
	e := newRepoEnv(t)
	e.write("apps/web/src/big.tsx", edited(0))
	base := e.commit("more")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.ok(8, base, e.commit("the badge (T8)"))
	owner := e.git("rev-parse", "HEAD")
	for i, c := range []struct {
		edit       int
		holds, fix bool
		lines      int
	}{{20, true, true, 40}, {40, true, true, 80}, {70, true, true, 140}, {76, false, false, 152}} {
		e.git("checkout", "-q", "main")
		e.write("go/a.go", fmt.Sprintf("package a\n\n// %d\n", i))
		e.commit(fmt.Sprintf("main %d", i))
		e.git("checkout", "-q", "work")
		e.git("rebase", "-q", "main")
		e.write("apps/web/src/big.tsx", edited(c.edit))
		tip := e.commit(fmt.Sprintf("fix %d (T8)", i))
		base := e.git("merge-base", "main", tip)
		ch, err := gitrun.ChangeBetween(e.repo, base, tip)
		if err != nil {
			t.Fatal(err)
		}
		h, err := Holds(e.d, e.repo, 8, ch)
		if err != nil || h.Holds != c.holds || h.Fix != c.fix || h.Lines != c.lines || !h.Owner || h.Over == nil || h.Over.Tip != owner {
			t.Fatalf("version %d: Holds = %+v, %v", i, h, err)
		}
		if h.Holds {
			e.autoOK(8, base, tip)
		}
	}
}

// A Send back after the owner's OK leaves no OK of his under a later automatic one: a fix over that does not hold.
func TestAFixOverAnAutomaticOKAfterASendBackDoesNotHold(t *testing.T) {
	e := newRepoEnv(t)
	base := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "-b", "work")
	e.write("apps/web/src/a.tsx", "a\nB\nc\n")
	e.ok(8, base, e.commit("the badge (T8)"))
	if err := db.AddVerdict(e.d, 8, "p1", db.VerdictRedo, 0); err != nil {
		t.Fatal(err)
	}
	e.write("apps/web/src/a.tsx", "a\nB\nC\n")
	e.autoOK(8, base, e.commit("again (T8)"))
	e.write("apps/web/src/a.tsx", "A\nB\nC\n")
	ch, err := gitrun.ChangeBetween(e.repo, base, e.commit("more (T8)"))
	if err != nil {
		t.Fatal(err)
	}
	if h, err := Holds(e.d, e.repo, 8, ch); err != nil || h.Holds || !h.Fix || h.Owner {
		t.Fatalf("Holds = %+v, %v", h, err)
	}
}
