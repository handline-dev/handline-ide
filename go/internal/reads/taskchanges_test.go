package reads

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// changesRepo is a repo cloned from a bare origin, worked by agent wb in a worktree of its own; it is wb's workspace folder.
type changesRepo struct {
	t        *testing.T
	e        *Env
	repo, wt string
	commits  int // how many commits commit made: each gets its own author date, the key a recorded commit is found by
}

func newChangesRepo(t *testing.T, e *Env) *changesRepo {
	t.Helper()
	dir := t.TempDir()
	r := &changesRepo{t: t, e: e, repo: filepath.Join(dir, "proj"), wt: filepath.Join(dir, "proj-wb")}
	r.git(dir, "init", "-q", "--bare", "-b", "main", "origin.git")
	r.git(dir, "clone", "-q", filepath.Join(dir, "origin.git"), "proj")
	r.git(r.repo, "commit", "-q", "--allow-empty", "-m", "start")
	r.git(r.repo, "push", "-q", "origin", "HEAD:main")
	r.git(r.repo, "worktree", "add", "-q", "-b", "wb-work", r.wt)
	teamtest.Set(t, e.Home, "wb", "repo", r.repo)
	run(t, e, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'idle', 1, ?)", teamtest.Key(t, e.Home, "wb"), r.wt)
	return r
}

func (r *changesRepo) git(dir string, args ...string) string {
	r.t.Helper()
	return r.gitEnv(nil, dir, args...)
}

// gitEnv runs git with env added, such as a commit date.
func (r *changesRepo) gitEnv(env []string, dir string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit writes the files (name, text pairs) in dir and commits them with subject; it is the new commit's sha. The tasks the subject's
// last parenthesis names get it recorded in their change, as their finish would have.
func (r *changesRepo) commit(dir, subject string, files ...string) string {
	r.t.Helper()
	for i := 0; i < len(files); i += 2 {
		if err := os.WriteFile(filepath.Join(dir, files[i]), []byte(files[i+1]), 0o644); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git(dir, "add", "-A")
	r.commits++
	r.git(dir, "commit", "-q", "-m", subject, "--date="+time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(r.commits)*time.Minute).Format(time.RFC3339))
	sha := r.git(dir, "rev-parse", "HEAD")
	at, err := strconv.ParseInt(r.git(dir, "log", "-1", "--format=%at"), 10, 64)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, tid := range gitrun.NamedTasks(subject) {
		ch, err := db.TaskChangeOf(r.e.DB, tid)
		if err != nil {
			r.t.Fatal(err)
		}
		if ch == nil {
			ch = &db.RecordedChange{Task: tid, Repo: dir}
		}
		ch.Commits = append(ch.Commits, gitrun.AuthoredCommit{SHA: sha, Key: gitrun.AuthorKey{Date: at, Email: "t@t"}, Subject: subject})
		if err := db.RecordTaskChange(r.e.DB, *ch, 1); err != nil {
			r.t.Fatal(err)
		}
	}
	return sha
}

func changesOf(t *testing.T, e *Env, params string) map[string]any {
	t.Helper()
	var p map[string]any
	d := json.NewDecoder(strings.NewReader(params))
	d.UseNumber()
	if err := d.Decode(&p); err != nil {
		t.Fatal(err)
	}
	got, err := e.taskChanges(nil, p)
	if err != nil {
		t.Fatalf("%s: %v", params, err)
	}
	b, _ := json.Marshal(got)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out
}

func subjects(got map[string]any) []string {
	var s []string
	for _, c := range got["commits"].([]any) {
		s = append(s, c.(map[string]any)["subject"].(string))
	}
	return s
}

func addTask(t *testing.T, e *Env, id, owner string) {
	t.Helper()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(?, 'x', ?, 'p1', 1)", id, owner)
}

func TestTaskFileReadsOnlyChangedSections(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	addTask(t, e, "7", teamtest.Key(t, e.Home, "wb"))
	first := r.commit(r.wt, "First (T7)", "a.txt", "one\ntwo\nthree\n")
	second := r.commit(r.wt, "Second (T7)", "b.txt", "other\n", ".env", "fixture\n")
	params := map[string]any{"task": json.Number("7"), "repo": "proj", "commit": second, "path": "a.txt", "from": json.Number("2"), "to": json.Number("20")}
	got, err := e.taskFile(nil, params)
	if err != nil {
		t.Fatal(err)
	}
	page := got.(map[string]any)
	if strings.Join(page["lines"].([]string), ",") != "two,three" || page["total"] != 3 || page["to"] != 3 {
		t.Fatalf("wrong committed page: %v", page)
	}
	params["from"], params["to"] = json.Number("10"), json.Number("20")
	got, err = e.taskFile(nil, params)
	if err != nil || got.(map[string]any)["to"] != 3 {
		t.Fatalf("page past end: %v %v", got, err)
	}
	params["from"] = json.Number("2")
	for _, test := range []struct{ commit, path string }{{first, "b.txt"}, {second, "secret.txt"}, {strings.Repeat("a", 40), "a.txt"}} {
		params["commit"], params["path"] = test.commit, test.path
		if _, err := e.taskFile(nil, params); err == nil {
			t.Fatalf("allowed unrelated file: %+v", test)
		}
	}
	params["commit"], params["path"] = second, ".env"
	if _, err := e.taskFile(nil, params); err == nil {
		t.Fatal("allowed a secret file")
	}
	params["commit"], params["path"], params["to"] = second, "a.txt", json.Number("2002")
	if _, err := e.taskFile(nil, params); err == nil {
		t.Fatal("allowed more than 2000 lines")
	}
}

func TestSectionsNameEachRightHandCommit(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	addTask(t, e, "7", teamtest.Key(t, e.Home, "wb"))
	first := r.commit(r.wt, "First (T7)", "a.txt", "first\n")
	second := r.commit(r.wt, "Second (T7)", "b.txt", "second\n")
	params := `{"task":7,"files":[{"repo":"proj","path":"a.txt"},{"repo":"proj","path":"b.txt"}]}`
	got := changesOf(t, e, params)
	sections := got["sections"].([]any)
	if len(sections) != 2 || sections[0].(map[string]any)["commit"] != second || sections[1].(map[string]any)["commit"] != second {
		t.Fatalf("contiguous range must use its end: %v", sections)
	}
	commits, err := e.commitsForTask(7)
	if err != nil {
		t.Fatal(err)
	}
	if root, err := sectionRoot(commits, "proj", second, "a.txt"); err != nil || root != r.repo {
		t.Fatalf("range end for first file: %q %v", root, err)
	}
	if root, err := sectionRoot(commits, "proj", first, "b.txt"); err != nil || root != "" {
		t.Fatalf("unrelated file at first commit: %q %v", root, err)
	}
	r.commit(r.wt, "Other", "other.txt", "other\n")
	third := r.commit(r.wt, "Third (T7)", "a.txt", "third\n")
	got = changesOf(t, e, params)
	sections = got["sections"].([]any)
	if len(sections) != 3 || sections[0].(map[string]any)["commit"] != first || sections[1].(map[string]any)["commit"] != third || sections[2].(map[string]any)["commit"] != second {
		t.Fatalf("noncontiguous sections must use their own commits: %v", sections)
	}
}

// A task's commits are its recorded ones, found by their author key landed or on an agent's branch; a copy (a cherry-pick, a rebase)
// shows once (the landed one when there is one), and another task's commits are not its own.
func TestATasksCommitsAreItsRecordedOnesOnMainAndOnAnyBranch(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	wb := teamtest.Key(t, e.Home, "wb")
	addTask(t, e, "7", wb)
	addTask(t, e, "8", wb)

	r.git(r.wt, "fetch", "-q", "origin")
	r.git(r.wt, "reset", "-q", "--hard", "origin/main")
	landed := r.commit(r.wt, "Landed part (T7)", "a.txt", "a\n")
	r.git(r.wt, "push", "-q", "origin", "HEAD:main")
	r.commit(r.wt, "Not this one (T71)", "x.txt", "x\n")
	r.commit(r.wt, "Nor this (T70) fixing T7 (see notes)", "y.txt", "y\n")
	both := r.commit(r.wt, "Shared work (T5, T7)", "b.txt", "b\n")
	// the lander's later copy of the landed commit and of the branch's last one: each shows once, the landed one kept
	later := []string{"GIT_COMMITTER_DATE=@3786825600 +0000"}
	r.git(r.repo, "checkout", "-q", "-b", "lander-t7", "origin/main~1")
	r.gitEnv(later, r.repo, "cherry-pick", "-x", landed)
	r.gitEnv(later, r.repo, "cherry-pick", both)
	copyOfBoth := r.git(r.repo, "rev-parse", "HEAD")

	got := changesOf(t, e, `{"task": 7, "files": [{"repo": "proj", "path": "a.txt"}, {"repo": "proj", "path": "b.txt"}]}`)
	if s := subjects(got); len(s) != 2 || s[0] != "Landed part (T7)" || s[1] != "Shared work (T5, T7)" {
		t.Fatalf("the task's commits, once each, oldest first: %q", s)
	}
	cs := got["commits"].([]any)
	first, second := cs[0].(map[string]any), cs[1].(map[string]any)
	if first["sha"] != landed || first["landed"] != true || first["branch"] != "main" || first["agent"] != nil || first["repo"] != "proj" {
		t.Fatalf("the landed copy, not the lander's: %v", first)
	}
	if second["landed"] != false || second["branch"] != "main" || second["sha"] != copyOfBoth || second["agent"] != nil || second["files"] != float64(1) || second["added"] != float64(1) {
		t.Fatalf("the newest copy of the branch's commit, the lander's, which no agent's worktree has checked out: %v", second)
	}
	r.git(r.repo, "checkout", "-q", "main")
	r.git(r.repo, "branch", "-q", "-D", "lander-t7")
	if c := changesOf(t, e, `{"task": 7}`)["commits"].([]any)[1].(map[string]any); c["sha"] != both || c["agent"] != wb {
		t.Fatalf("wb's branch holds it: %v", c)
	}
	if !strings.Contains(got["diff"].(string), "+++ b/a.txt") || !strings.Contains(got["diff"].(string), "+++ b/b.txt") ||
		strings.Contains(got["diff"].(string), "x.txt") || strings.Contains(got["diff"].(string), "y.txt") {
		t.Fatalf("the whole task's diff is its commits' alone:\n%s", got["diff"])
	}
	if f := got["files"].([]any); len(f) != 2 || f[0].(map[string]any)["path"] != "a.txt" || f[1].(map[string]any)["path"] != "b.txt" {
		t.Fatalf("files in path order: %v", f)
	}

	one := changesOf(t, e, `{"task": 7, "commit": "`+landed[:10]+`", "files": [{"repo": "proj", "path": "b.txt"}]}`)
	if one["commit"] != landed || len(one["files"].([]any)) != 1 || strings.Contains(one["diff"].(string), "b.txt") || len(one["commits"].([]any)) != 2 {
		t.Fatalf("one commit's files, with every commit still listed: %v", one)
	}

	refusesBadAsks(t, e, landed)
}

// refusesBadAsks: task 8 has no commits; a task named not by its number, a commit not hex, files not {repo, path}, a task or commit
// that is not there are refused.
func refusesBadAsks(t *testing.T, e *Env, landed string) {
	t.Helper()
	if none := changesOf(t, e, `{"task": 8}`); len(none["commits"].([]any)) != 0 || none["diff"] != "" || len(none["files"].([]any)) != 0 {
		t.Fatalf("a task with no commits: %v", none)
	}
	for p, code := range map[string]string{`{"task": "T7"}`: "bad_request", `{"task": 7, "commit": "zz"}`: "bad_request",
		`{"task": 7, "files": ["a.txt"]}`: "bad_request", `{"task": 7, "files": [{"path": "a.txt"}]}`: "bad_request",
		`{"task": 999}`: "not_found", `{"task": 8, "commit": "` + landed + `"}`: "not_found"} {
		var params map[string]any
		d := json.NewDecoder(strings.NewReader(p))
		d.UseNumber()
		_ = d.Decode(&params)
		var re *rpc.Error
		if _, err := e.taskChanges(nil, params); !errors.As(err, &re) || re.Code != code {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

// Commits that follow each other are one range, a file changed twice shown once with its final change; the diff stops whole files
// short of the cap and names the files left out.
func TestARunOfCommitsIsOneRangeAndTheDiffIsCappedByWholeFiles(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	wb := teamtest.Key(t, e.Home, "wb")
	addTask(t, e, "9", wb)
	r.commit(r.wt, "First (T9)", "f.txt", "one\n")
	r.commit(r.wt, "Second (T9)", "f.txt", "two\n", "big.txt", strings.Repeat("0123456789abcdef\n", maxChangesBytes/16), "z.txt", "z\n")

	got := changesOf(t, e, `{"task": 9, "files": [{"repo": "proj", "path": "f.txt"}, {"repo": "proj", "path": "big.txt"}, {"repo": "proj", "path": "z.txt"}]}`)
	files := got["files"].([]any)
	if len(files) != 3 {
		t.Fatalf("three files: %v", files)
	}
	f := files[1].(map[string]any)
	if f["path"] != "f.txt" || f["added"] != float64(1) || f["deleted"] != float64(0) {
		t.Fatalf("f.txt from before the first to after the second: %v", f)
	}
	diff := got["diff"].(string)
	if !strings.Contains(diff, "+two") || strings.Contains(diff, "+one") || !strings.Contains(diff, "+z") {
		t.Fatalf("the range's diff:\n%.400s", diff)
	}
	if left := got["left_out"].([]any); got["truncated"] != true || len(left) != 1 || left[0] != "big.txt" || strings.Contains(diff, "big.txt") {
		t.Fatalf("big.txt left out whole: %v", left)
	}
	// a commit with no parent is diffed against the empty tree
	addTask(t, e, "10", wb)
	r.git(r.wt, "checkout", "-q", "--orphan", "fresh")
	r.git(r.wt, "rm", "-rqf", ".")
	r.commit(r.wt, "Root (T10)", "r.txt", "r\n")
	if root := changesOf(t, e, `{"task": 10, "files": [{"repo": "proj", "path": "r.txt"}]}`); !strings.Contains(root["diff"].(string), "+++ b/r.txt") {
		t.Fatalf("a root commit's diff: %v", root)
	}
}

// A path with letters above ASCII reads the same in the files and in the diff's own lines, which name it without quotes.
func TestATasksDiffWritesANonASCIIPathAsItIs(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	addTask(t, e, "9", teamtest.Key(t, e.Home, "wb"))
	sha := r.commit(r.wt, "Menu (T9)", "café.txt", "one\n")
	ask := `"files": [{"repo": "proj", "path": "café.txt"}]`
	for _, params := range []string{`{"task": 9, ` + ask + `}`, `{"task": 9, "commit": "` + sha + `", ` + ask + `}`} {
		got := changesOf(t, e, params)
		files := got["files"].([]any)
		if len(files) != 1 || files[0].(map[string]any)["path"] != "café.txt" {
			t.Fatalf("%s: the file by its name: %v", params, files)
		}
		if diff := got["diff"].(string); !strings.Contains(diff, "diff --git a/café.txt b/café.txt\n") || !strings.Contains(diff, "+++ b/café.txt\n") {
			t.Fatalf("%s: the diff names it without quotes:\n%s", params, diff)
		}
	}
}

// The diff holds only the files asked for, by the same rules as the whole task's, and none without files; files and commits stay whole.
func TestTheDiffHoldsOnlyTheFilesAskedFor(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	wb := teamtest.Key(t, e.Home, "wb")
	diffOf := func(params string) (string, []any) {
		got := changesOf(t, e, params)
		return got["diff"].(string), got["files"].([]any)
	}

	addTask(t, e, "11", wb) // one range
	r.commit(r.wt, "One (T11)", "a.txt", "a1\n", "b.txt", "b1\n", "c.txt", "c1\n")
	r.commit(r.wt, "Two (T11)", "a.txt", "a2\n", "c.txt", "c2\n")
	if diff, files := diffOf(`{"task": 11}`); diff != "" || len(files) != 3 {
		t.Fatalf("no files asked: no diff, every file: %q %v", diff, files)
	}
	diff, files := diffOf(`{"task": 11, "files": [{"repo": "proj", "path": "c.txt"}, {"repo": "proj", "path": "a.txt"}, {"repo": "other", "path": "b.txt"}]}`)
	if len(files) != 3 || !strings.Contains(diff, "+a2") || strings.Contains(diff, "+a1") || !strings.Contains(diff, "+c2") || strings.Contains(diff, "b.txt") ||
		strings.Index(diff, "a.txt") > strings.Index(diff, "c.txt") {
		t.Fatalf("a.txt and c.txt of the range, in the files' order, not proj's b.txt:\n%s", diff)
	}

	addTask(t, e, "15", wb) // a name git prints quoted
	r.commit(r.wt, "Quoted (T15)", "q\"t.txt", "quoted\n", "plain.txt", "p\n")
	if diff, _ := diffOf(`{"task": 15, "files": [{"repo": "proj", "path": "\"q\\\"t.txt\""}]}`); !strings.Contains(diff, "+quoted") || strings.Contains(diff, "plain.txt") {
		t.Fatalf("the quoted name's diff alone:\n%s", diff)
	}

	addTask(t, e, "12", wb) // sections: another task's commit between
	r.commit(r.wt, "First (T12)", "p.txt", "p1\n", "q.txt", "q1\n")
	r.commit(r.wt, "Between (T13)", "p.txt", "between\n")
	r.commit(r.wt, "Last (T12)", "p.txt", "p2\n", "q.txt", "q2\n")
	diff, files = diffOf(`{"task": 12, "files": [{"repo": "proj", "path": "p.txt"}]}`)
	if len(files) != 2 || strings.Count(diff, "diff --git a/p.txt") != 2 || !strings.Contains(diff, "+p1") || !strings.Contains(diff, "+p2") || strings.Contains(diff, "q.txt") {
		t.Fatalf("p.txt's two sections, not q.txt:\n%s", diff)
	}
	if f := files[0].(map[string]any); f["path"] != "p.txt" || f["added"] != float64(2) || f["deleted"] != float64(1) {
		t.Fatalf("p.txt's counts are both commits': %v", f)
	}

	// two repos: the same path in each is two files, asked for by repo
	other := filepath.Join(t.TempDir(), "other")
	r.git(filepath.Dir(other), "init", "-q", "-b", "main", other)
	r.commit(other, "Base", "keep.txt", "k\n")
	r.git(other, "update-ref", "refs/remotes/origin/main", "HEAD")
	addTask(t, e, "14", "nobody")
	teamtest.Set(t, e.Home, "wc", "repo", other)
	r.commit(r.wt, "Here (T14)", "same.txt", "proj side\n")
	r.commit(other, "There (T14)", "same.txt", "other side\n")
	diff, files = diffOf(`{"task": 14, "files": [{"repo": "other", "path": "same.txt"}]}`)
	if len(files) != 2 || !strings.Contains(diff, "+other side") || strings.Contains(diff, "+proj side") {
		t.Fatalf("other's same.txt alone of %v:\n%s", files, diff)
	}
}

// farMachine is another machine that runs git here and counts what it was asked.
type farMachine struct {
	gitrun.Local
	n     atomic.Int64
	pages atomic.Int64
}

func (a *farMachine) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	a.n.Add(1)
	return a.Local.Git(dir, limit, args...)
}

func (a *farMachine) Lines(dir, commit, path string, from, to int, limit time.Duration) (gitrun.LinesResult, error) {
	a.pages.Add(1)
	return a.Local.Lines(dir, commit, path, from, to, limit)
}

// A task's commits in a project on another machine are read there, with the same diff; with that machine offline the read says so.
func TestATasksChangesOnAnotherMachineAreReadThere(t *testing.T) {
	e := testEnv(t)
	r := newChangesRepo(t, e)
	addTask(t, e, "7", teamtest.Key(t, e.Home, "wb"))
	sha := r.commit(r.wt, "Work (T7)", "a.txt", "a\n")
	params := `{"task": 7, "files": [{"repo": "proj", "path": "a.txt"}]}`
	here := changesOf(t, e, params)

	root := filepath.Dir(r.repo)
	there := &farMachine{}
	var offline atomic.Bool
	defer gitrun.Place(func(dir string) (gitrun.Machine, error) {
		switch {
		case !strings.HasPrefix(dir, root):
			return nil, nil
		case offline.Load():
			return nil, errors.New("Mac mini is offline")
		}
		return there, nil
	})()
	got := changesOf(t, e, params)
	if there.n.Load() == 0 || got["diff"] != here["diff"] || len(got["commits"].([]any)) != 1 || subjects(got)[0] != "Work (T7)" {
		t.Fatalf("read there (%d calls): %v", there.n.Load(), got)
	}
	page, err := e.taskFile(nil, map[string]any{"task": json.Number("7"), "repo": "proj", "commit": sha, "path": "a.txt", "from": json.Number("1"), "to": json.Number("2")})
	if err != nil || there.pages.Load() != 1 || page.(map[string]any)["total"] != 1 {
		t.Fatalf("remote page: %v, %v, calls %d", page, err, there.pages.Load())
	}
	offline.Store(true)
	var re *rpc.Error
	if _, err := e.taskChanges(nil, map[string]any{"task": json.Number("7")}); !errors.As(err, &re) || re.Message != "Mac mini is offline" {
		t.Fatalf("offline: %v", err)
	}
}

// Commits of two tasks made in the same second share their author key, as every agent of a clone commits under its one email: each
// task's commits are its own alone, the landed one found again by its subject after a rebase gave it a new sha.
func TestCommitsSharingAnAuthorKeyAreEachTheirOwnTasks(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	r := newChangesRepo(t, e)
	wb := teamtest.Key(t, e.Home, "wb")
	addTask(t, e, "7", wb)
	addTask(t, e, "8", wb)
	sameSecond := []string{"GIT_AUTHOR_DATE=2026-01-01T10:00:00Z"}
	record := func(tid int64, subject string) string {
		r.gitEnv(sameSecond, r.wt, "commit", "-q", "--allow-empty", "-m", subject)
		sha := r.git(r.wt, "rev-parse", "HEAD")
		at, _ := strconv.ParseInt(r.git(r.wt, "log", "-1", "--format=%at"), 10, 64)
		c := gitrun.AuthoredCommit{SHA: sha, Key: gitrun.AuthorKey{Date: at, Email: "t@t"}, Subject: subject}
		if err := db.RecordTaskChange(r.e.DB, db.RecordedChange{Task: tid, Repo: r.wt, Commits: []gitrun.AuthoredCommit{c}}, 1); err != nil {
			t.Fatal(err)
		}
		return sha
	}
	r.git(r.wt, "fetch", "-q", "origin")
	r.git(r.wt, "reset", "-q", "--hard", "origin/main")
	r.commit(r.wt, "Elsewhere", "e.txt", "e\n")
	r.git(r.wt, "checkout", "-q", "-b", "wb-seven", "origin/main")
	seven := record(7, "Seven")
	r.git(r.wt, "checkout", "-q", "wb-work")
	eight := record(8, "Eight")
	r.git(r.wt, "rebase", "-q", "--keep-empty", "wb-seven") // a new sha for eight, then landed with seven
	r.git(r.wt, "push", "-q", "origin", "HEAD:main")
	r.git(r.wt, "branch", "-q", "-D", "wb-seven")
	landedEight := r.git(r.wt, "rev-parse", "HEAD")
	if landedEight == eight {
		t.Fatal("the rebase kept eight's sha")
	}
	for tid, want := range map[string]string{"7": seven, "8": landedEight} {
		cs := changesOf(t, e, `{"task": `+tid+`}`)["commits"].([]any)
		if len(cs) != 1 || cs[0].(map[string]any)["sha"] != want {
			t.Fatalf("task %s's commits: %v, want %s", tid, cs, want)
		}
	}
}
