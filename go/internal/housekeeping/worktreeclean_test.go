package housekeeping

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

// Each folder of a gone holder or an idle temp goes only when nothing keeps it; every other stays for its own reason.
func TestTheWorktreeCleanRemovesOnlyWhatNobodyNeeds(t *testing.T) {
	root := worktreeprune.Real(t.TempDir())
	main := filepath.Join(root, "main")
	git := func(dir string, args ...string) string {
		t.Helper()
		r := gitrun.Run(dir, args...)
		if r.RC != 0 {
			t.Fatalf("git %v in %s: %s", args, dir, r.Stderr)
		}
		return strings.TrimSpace(r.Stdout)
	}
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
		('a1', 'IDLE', 0, 1), ('a2', 'IDLE', 0, 1), ('a3', 'IDLE', 0, `+strconv.FormatInt(now-3600, 10)+`), ('a4', 'IDLE', 0, 1),
		('a5', 'IDLE', 0, 1), ('a6', 'RUNNING', 0, 0)`)
	wts := map[string]string{}
	add := func(name, holder, pin string) {
		wts[name] = filepath.Join(root, name)
		git(main, "worktree", "add", "-q", "-b", name, wts[name])
		storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo, holder, pinned_to) VALUES('"+wts[name]+"', '"+main+"', '"+holder+"', NULLIF('"+pin+"', ''))")
	}
	add("gone-landed", "a99", "")
	add("gone-rebased", "a99", "")
	add("gone-ahead", "a99", "")
	add("gone-untracked", "a99", "")
	add("gone-pinned", "a99", "founder")
	add("gone-locked", "a99", "")
	add("gone-worked-in", "a99", "")
	add("temp-idle", "a2", "")
	add("temp-recent", "a3", "")
	add("temp-hired", "a4", "")
	add("temp-open", "a6", "")
	add("own-agent", "a1", "")
	write(filepath.Join(wts["gone-rebased"], "f.txt"), "x")
	git(wts["gone-rebased"], "add", "f.txt")
	git(wts["gone-rebased"], "commit", "-q", "-m", "work")
	git(main, "cherry-pick", git(wts["gone-rebased"], "rev-parse", "HEAD"))
	write(filepath.Join(wts["gone-ahead"], "g.txt"), "y")
	git(wts["gone-ahead"], "add", "g.txt")
	git(wts["gone-ahead"], "commit", "-q", "-m", "unlanded")
	write(filepath.Join(wts["gone-untracked"], "new.txt"), "x")
	git(main, "worktree", "lock", wts["gone-locked"])
	storetest.Exec(t, q, "UPDATE agent_state SET worktree = 'r::"+wts["gone-worked-in"]+"' WHERE agent = 'a5'")
	missing := filepath.Join(root, "gone-missing")
	storetest.Exec(t, q, "INSERT INTO worktree_folders(path, repo, holder) VALUES('"+missing+"', '"+main+"', 'a99')")

	if err := (&WorktreeClean{Log: func(string) {}}).Check(q, now); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]bool{ // folder there, row there
		"gone-landed": {false, false}, "gone-rebased": {false, false}, "gone-missing": {false, false},
		"gone-ahead": {true, true}, "gone-untracked": {true, true}, "gone-pinned": {true, true}, "gone-locked": {true, true},
		"gone-worked-in": {true, true}, "temp-idle": {false, true}, "temp-recent": {true, true}, "temp-hired": {true, true}, "temp-open": {true, true},
		"own-agent": {true, true},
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
	if strings.Contains(git(main, "worktree", "list"), "gone-landed") {
		t.Error("git still lists a removed worktree")
	}
}
