package taskwrites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

// knownFolder makes dir a folder of a workspace of its own in home: a done may name it, and no agent of the test works there.
func knownFolder(t *testing.T, home, dir string) {
	t.Helper()
	d := teamtest.Seed(t, home, "folders")
	if _, err := d.Exec("UPDATE workspaces SET added_folders = json_insert(added_folders, '$[#]', ?) WHERE name = 'folders'", dir); err != nil {
		t.Fatal(err)
	}
}

// Git runs what a repository's config names, so a done asks it only in a folder of a workspace, a worktree of the pool or the agent's
// own: a folder inside one is asked as that one, and any other folder a done names with a sha is refused, never asked.
func TestADoneAsksGitOnlyInAFolderOfAWorkspaceOrAWorktree(t *testing.T) {
	t.Parallel()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	home, root := t.TempDir(), t.TempDir()
	// each folder is a repository of its own, with a commit on its main that no other has
	folder := func(name string) (dir, sha string) {
		dir = filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		git := gitIn(t, dir)
		git("init", "-q", "-b", "main")
		git("commit", "-q", "--allow-empty", "-m", "in "+name)
		return dir, git("rev-parse", "HEAD")
	}
	repo, onRepo := folder("repo")
	desk, onDesk := folder("desk")
	own, onOwn := folder("own")
	nested, onNested := folder("repo/nested")
	stray, onStray := folder("stray")
	if err := os.Mkdir(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(stray, filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	teamtest.Set(t, home, "w", "repo", repo)
	teamtest.Seed(t, home, "boss")
	if _, err := teamtest.DB(t, home).Exec("INSERT INTO worktree_folders(path, repo) VALUES(?, ?)", desk, repo); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES('w', 'IDLE', 1, ?)", "r1::"+own); err != nil {
		t.Fatal(err)
	}
	for id := 1; id <= 9; id++ {
		if _, err := d.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, expects) VALUES(?, 'needs sha', 'w', 'boss', 1, 'report')", id); err != nil {
			t.Fatal(err)
		}
	}
	done := func(task int, evidence, in string) map[string]any {
		return call(t, writesServer("w", d, home, &fakeTeller{}), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":%d,"request_id":"k%d","evidence":%q,"repo":%q}}`,
			task, task, evidence, in))[0]
	}
	open := func(task int) bool {
		var at any
		if err := d.QueryRow("SELECT done_at FROM tasks WHERE id = ?", task).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at == nil
	}

	for i, c := range []struct{ why, sha, in string }{
		{"its workspace's folder", onRepo, repo},
		{"a folder inside it, asked as the folder", onRepo, filepath.Join(repo, "pkg")},
		{"a worktree of the pool", onDesk, desk},
		{"the worktree it works in", onOwn, own},
	} {
		if r := done(i+1, c.sha, c.in); r["result"] == nil || open(i+1) {
			t.Fatalf("%s: %v", c.why, r)
		}
	}
	for i, c := range []struct{ why, sha, in, want string }{
		{"a folder of no workspace", onStray, stray, "a sha is checked in a folder of a workspace or an agent's worktree: " + stray + " is in none"},
		{"a link out of its folder", onStray, filepath.Join(repo, "link"), "a sha is checked in a folder of a workspace or an agent's worktree: " + filepath.Join(repo, "link") + " is in none"},
		{"a repository inside its folder is not asked: the folder is", onNested, nested, onNested + " is not an ancestor of main"},
	} {
		r := done(i+5, c.sha, c.in)
		if got := errText(r); !strings.HasPrefix(got, c.want) || !open(i+5) {
			t.Fatalf("%s: %q, want %q (%v)", c.why, got, c.want, r)
		}
	}
	if e, _ := done(5, onStray, stray)["error"].(map[string]any); fmt.Sprint(e["data"]) != "map[code:bad_request field:repo]" {
		t.Fatalf("a folder of no workspace is a bad repo: %v", e)
	}
	// hl names the folder it is typed in on every done: one with no sha to check is taken wherever it is typed
	if r := done(8, "built it", stray); r["result"] == nil || open(8) {
		t.Fatalf("words, typed in a folder of no workspace: %v", r)
	}
}
