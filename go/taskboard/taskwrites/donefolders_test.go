package taskwrites

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/taskresult"
)

// An agent that works in folder A closes a task with a commit that is only in folder B of the same workspace: it is found there. A sha
// in no folder is refused, naming each folder looked in.
func TestDoneFindsItsShaInAnotherFolderOfTheWorkspace(t *testing.T) {
	t.Parallel()
	d, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	home := t.TempDir()
	folder := func() (string, string) {
		dir := t.TempDir()
		git := gitIn(t, dir)
		git("init", "-q", "-b", "main")
		git("commit", "-q", "--allow-empty", "-m", "base")
		return dir, git("rev-parse", "HEAD")
	}
	a, _ := folder()
	b, onB := folder()
	teamtest.Set(t, home, "w", "repo", a)
	if _, err := teamtest.DB(t, home).Exec("UPDATE workspaces SET added_folders = json_array(?)", b); err != nil {
		t.Fatal(err)
	}
	teamtest.Seed(t, home, "boss")
	for id := 1; id <= 2; id++ {
		if _, err := d.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, expects) VALUES(?, 'needs sha', 'w', 'boss', 1, 'sha')", id); err != nil {
			t.Fatal(err)
		}
	}
	done := func(task int, sha string) map[string]any {
		return call(t, writesServer("w", d, home, &fakeTeller{}), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"task.done","params":{"task":%d,"request_id":"f%d","evidence":%q}}`,
			task, task, sha))[0]
	}

	if r := done(1, onB); r["result"] == nil {
		t.Fatalf("a commit of folder B, done by an agent of folder A: %v", r)
	}
	if got, err := taskresult.Get(d, 1); err != nil || got.Commit != onB || !got.Landed {
		t.Fatalf("%+v %v", got, err)
	}
	if got := errText(done(2, "abcdef1234")); !strings.HasSuffix(got, "; looked in "+a+", "+b) || !strings.HasPrefix(got, "abcdef1234 is not an ancestor of main") {
		t.Fatalf("a sha in no folder: %q", got)
	}
}
