package housekeeping

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

// gitOut runs git in dir and gives its output, trimmed; the test stops when git fails.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	r := gitrun.Run(dir, args...)
	if r.RC != 0 {
		t.Fatalf("git %v in %s: %s", args, dir, r.Stderr)
	}
	return strings.TrimSpace(r.Stdout)
}

// Each folder of a gone holder or an idle temp goes only when nothing keeps it; every other stays for its own reason.
func TestTheWorktreeCleanRemovesOnlyWhatNobodyNeeds(t *testing.T) {
	root := worktreeprune.Real(t.TempDir())
	main := filepath.Join(root, "main")
	git := func(dir string, args ...string) string { return gitOut(t, dir, args...) }
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(main, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(main, ".keep"), "")
	git(main, "init", "-q", "-b", "main")
	git(main, "config", "user.name", "t")
	git(main, "config", "user.email", "t@t")
	git(main, "add", ".keep")
	git(main, "commit", "-q", "--allow-empty", "-m", "start")
	q := storetest.Open(t)
	storetest.Exec(t, q, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)")
	storetest.Exec(t, q, `INSERT INTO agents(id, workspace, name, owner, created_at, hired_from, hired_for) VALUES
		(1, 1, 'core', 'p1', 0, NULL, NULL), (2, 1, 'core-2', 'p1', 0, 'a1', NULL), (3, 1, 'core-3', 'p1', 0, 'a1', NULL),
		(4, 1, 'core-4', 'p1', 0, 'a1', 9), (5, 1, 'other', 'p1', 0, NULL, NULL), (6, 1, 'core-6', 'p1', 0, 'a1', NULL)`)
	const now = int64(10 * 24 * 3600)
	storetest.Exec(t, q, `INSERT INTO agent_state(agent, state, updated, closed_at) VALUES
		('a1', 'IDLE', 0, 1), ('a2', 'IDLE', 0, 1), ('a3', 'IDLE', 0, `+"?"+`), ('a4', 'IDLE', 0, 1),
		('a5', 'IDLE', 0, 1), ('a6', 'RUNNING', 0, 0)`, strconv.FormatInt(now-3600, 10))
	wts := map[string]string{}
	add := func(name, holder, pin string) {
		wts[name] = filepath.Join(root, name)
		git(main, "worktree", "add", "-q", "-b", name, wts[name])
		storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo, holder, pinned_to) VALUES(?, ?, NULLIF(?, ''), NULLIF(?, ''))", wts[name], main, holder, pin)
	}
	add("gone-landed", "a99", "")
	add("gone-rebased", "a99", "")
	add("gone-ahead", "a99", "")
	add("gone-untracked", "a99", "")
	add("gone-untracked-big", "a99", "")
	add("gone-tracked-change", "a99", "")
	add("gone-in-use", "a99", "")
	add("gone-pinned", "a99", "founder")
	add("gone-locked", "a99", "")
	add("gone-worked-in", "a99", "")
	add("temp-idle", "a2", "")
	add("temp-recent", "a3", "")
	add("temp-hired", "a4", "")
	add("temp-open", "a6", "")
	add("own-agent", "a1", "")
	add("free-idle", "", "")
	add("free-recent", "", "")
	add("free-pinned", "", "founder")
	add("free-ahead", "", "")
	add("free-folded", "", "")
	add("free-folded-partly", "", "")
	add("free-discarded", "", "")
	add("free-open", "", "")
	storetest.Exec(t, q, "UPDATE worktree_folders SET last_used = ? WHERE holder IS NULL AND path NOT LIKE '%free-recent'", now-2*TempIdle)
	storetest.Exec(t, q, "UPDATE worktree_folders SET last_used = ? WHERE path LIKE '%free-recent'", now-3600)
	// a task's branch the lander folded: its work is on main under other commits, which its done names as the landing
	const when = "2020-01-02T03:04:05Z"
	branchWork := func(name, file string) string {
		write(filepath.Join(wts[name], file), "branch")
		git(wts[name], "add", file)
		git(wts[name], "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--date", when, "-m", "work of "+name)
		return git(wts[name], "rev-parse", "HEAD")
	}
	foldOnMain := func(name, file string) string {
		write(filepath.Join(main, file), "folded")
		git(main, "add", file)
		git(main, "commit", "-q", "--date", when, "-m", "work of "+name)
		return git(main, "rev-parse", "HEAD")
	}
	task := func(id int, name, tip string, evidence, discarded string) {
		storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence, discarded_by) VALUES(?, 't', 'core', 'core', 0, NULLIF(?, ''), NULLIF(?, ''))", id, evidence, discarded)
		storetest.Exec(t, q, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(?, ?, ?, ?, 0)", id, main, name, tip)
	}
	sha := branchWork("free-folded", "fo.txt")
	task(1, "free-folded", sha, "Landed "+foldOnMain("free-folded", "fo.txt"), "")
	sha = branchWork("free-folded-partly", "fp.txt")
	task(2, "free-folded-partly", sha, "Landed 0000000000000000000000000000000000000000", "") // its landing commit is not on main
	sha = branchWork("free-discarded", "di.txt")
	task(3, "free-discarded", sha, "", "core")
	sha = branchWork("free-open", "op.txt")
	task(4, "free-open", sha, "", "")
	branchWork("free-ahead", "ah.txt")
	write(filepath.Join(wts["gone-rebased"], "f.txt"), "x")
	git(wts["gone-rebased"], "add", "f.txt")
	git(wts["gone-rebased"], "commit", "-q", "-m", "work")
	git(main, "cherry-pick", git(wts["gone-rebased"], "rev-parse", "HEAD"))
	write(filepath.Join(wts["gone-ahead"], "g.txt"), "y")
	git(wts["gone-ahead"], "add", "g.txt")
	git(wts["gone-ahead"], "commit", "-q", "-m", "unlanded")
	write(filepath.Join(wts["gone-untracked"], "new.txt"), "x")
	week := time.Now().Add(-7 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(wts["gone-untracked"], "new.txt"), week, week); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, q, "UPDATE worktree_folders SET last_used = ? WHERE path LIKE '%gone-ahead'", now-KeptShownAfter-1)
	storetest.Exec(t, q, "UPDATE worktree_folders SET last_used = ? WHERE path LIKE '%gone-locked'", now-3600)
	storetest.Exec(t, q, "INSERT INTO meta(name, value, updated) VALUES(?, 'old', 1), (?, 'old', 1)", worktreeprune.KeptPrefix+wts["gone-landed"], worktreeprune.KeptPrefix+wts["gone-locked"])
	write(filepath.Join(wts["gone-in-use"], "log.txt"), "still written")
	big, err := os.Create(filepath.Join(wts["gone-untracked-big"], "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(ScratchCap + 1); err != nil {
		t.Fatal(err)
	}
	big.Close()
	old := time.Now().Add(-7 * 24 * time.Hour)
	if err := os.Chtimes(big.Name(), old, old); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(wts["gone-tracked-change"], ".keep"), "edited")
	write(filepath.Join(wts["gone-tracked-change"], "new.txt"), "x")
	git(main, "worktree", "lock", wts["gone-locked"])
	storetest.Exec(t, q, "UPDATE agent_state SET worktree = ? WHERE agent = 'a5'", "r::"+wts["gone-worked-in"])
	missing := filepath.Join(root, "gone-missing")
	storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo, holder) VALUES(?, ?, 'a99')", missing, main)

	if err := (&WorktreeClean{Log: func(string) {}}).Check(q, now); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]bool{ // folder there, row there
		"gone-landed": {false, false}, "gone-rebased": {false, false}, "gone-missing": {false, false},
		"gone-ahead": {true, true}, "gone-untracked": {false, false}, "gone-untracked-big": {true, true}, "gone-in-use": {true, true}, "gone-tracked-change": {true, true}, "gone-pinned": {true, true}, "gone-locked": {true, true},
		"gone-worked-in": {true, true}, "temp-idle": {false, true}, "temp-recent": {true, true}, "temp-hired": {true, true}, "temp-open": {true, true},
		"own-agent": {true, true}, "free-idle": {false, false}, "free-recent": {true, true}, "free-pinned": {true, true},
		"free-ahead": {true, true}, "free-folded": {false, false}, "free-folded-partly": {true, true}, "free-discarded": {false, false},
		"free-open": {true, true},
	} {
		path := filepath.Join(root, name)
		_, err := os.Stat(path)
		var rows int
		if err := q.QueryRow("SELECT COUNT(*) FROM worktree_folders WHERE path = ?", path).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		if got := [2]bool{err == nil, rows == 1}; got != want {
			t.Errorf("%s: folder, row %v, want %v", name, got, want)
		}
	}
	// an idle folder kept for work says why, once idle over a week; a folder that went or is not idle that long has no row
	if why, ok, _ := db.Meta(q, worktreeprune.KeptPrefix+wts["gone-ahead"]); !ok || !strings.Contains(why, "gone-ahead") {
		t.Errorf("gone-ahead's kept reason is %q, want one naming its unmerged branch", why)
	}
	for _, name := range []string{"gone-landed", "gone-locked"} {
		if why, ok, _ := db.Meta(q, worktreeprune.KeptPrefix+wts[name]); ok {
			t.Errorf("%s has a kept reason %q, want none", name, why)
		}
	}
	if got := git(main, "show", "rescue/a99-"+time.Now().Format("2006-01-02")+":new.txt"); got != "x" {
		t.Errorf("the rescue branch holds %q for the untracked file, want x", got)
	}
	if strings.Contains(git(main, "worktree", "list"), "gone-landed") {
		t.Error("git still lists a removed worktree")
	}
}

// A temp finishes two tasks on one reused branch and the lander lands both under reworded commits; the folder goes after TempIdle.
// A worktree outside the pool, a subagent's, joins as a holderless side worktree and goes the same way once landed.
func TestAFolderWhoseTasksLandedUnderRewordedCommitsGoes(t *testing.T) {
	root := worktreeprune.Real(t.TempDir())
	main := filepath.Join(root, "main")
	git := func(dir string, args ...string) string { return gitOut(t, dir, args...) }
	commit := func(dir, file, subject string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(subject), 0o644); err != nil {
			t.Fatal(err)
		}
		git(dir, "add", file)
		git(dir, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", subject)
		return git(dir, "rev-parse", "HEAD")
	}
	if err := os.Mkdir(main, 0o755); err != nil {
		t.Fatal(err)
	}
	git(main, "init", "-q", "-b", "main")
	commit(main, ".keep", "start")
	q := storetest.Open(t)
	storetest.Exec(t, q, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'team', '', 0)")
	storetest.Exec(t, q, `INSERT INTO agents(id, workspace, name, owner, created_at, hired_from, hired_for) VALUES (2, 1, 'ui-7', 'p1', 0, 'a1', NULL)`)
	const now = int64(10 * 24 * 3600)
	storetest.Exec(t, q, "INSERT INTO agent_state(agent, state, updated, closed_at) VALUES ('a2', 'IDLE', 0, ?)", now-2*TempIdle)
	temp, stray, notLanded := filepath.Join(root, "ui-7"), filepath.Join(root, "agent-1"), filepath.Join(root, "agent-2")
	git(main, "worktree", "add", "-q", "-b", "ui-7", temp)
	git(main, "worktree", "add", "-q", "-b", "worktree-agent-1", stray)
	git(main, "worktree", "add", "-q", "-b", "worktree-agent-2", notLanded)
	storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo, holder) VALUES(?, ?, 'a2')", temp, main)
	storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo) VALUES(?, ?), (?, ?)", stray, main, notLanded, main)
	storetest.Exec(t, q, "UPDATE worktree_folders SET last_used = ? WHERE holder IS NULL", now-2*TempIdle)
	first, second := commit(temp, "a.txt", "first task"), commit(temp, "b.txt", "second task")
	third, lone := commit(stray, "c.txt", "subagent work"), commit(notLanded, "d.txt", "never landed")
	// the lander rewords them onto main
	landedFirst, landedSecond := commit(main, "a.txt", "First task, reworded"), commit(main, "b.txt", "Second task, reworded")
	landedThird := commit(main, "c.txt", "Subagent work, reworded")
	task := func(id int, evidence string, branches ...[2]string) {
		storetest.Exec(t, q, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence) VALUES(?, 't', 'core', 'core', 0, ?)", id, evidence)
		for _, b := range branches {
			storetest.Exec(t, q, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(?, ?, ?, ?, 0)", id, main, b[0], b[1])
		}
	}
	task(1, "Landed "+landedFirst, [2]string{"ui-7", first})
	task(2, "Landed "+landedSecond, [2]string{"ui-7", second}) // the second task's tip is the folder's HEAD
	task(3, "Landed "+landedThird, [2]string{"worktree-agent-1", third})
	task(4, "Landed 0000000000000000000000000000000000000000", [2]string{"worktree-agent-2", lone})
	if err := (&WorktreeClean{Log: func(string) {}}).Check(q, now); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{temp: false, stray: false, notLanded: true} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s: folder there %v, want %v", path, err == nil, want)
		}
	}
}
