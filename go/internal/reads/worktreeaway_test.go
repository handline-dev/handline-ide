package reads

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/fileon/fileontest"
	"github.com/handline/handline/go/protocol/rpc"
)

// The diff of a worktree on another machine takes its untracked files there, a file's own diff too, and still refuses a link; with
// that machine offline it says so by name.
func TestTheDiffOfAWorktreeOnAnotherMachineReadsItsFilesThere(t *testing.T) {
	e := testEnv(t)
	prAgent(t, e, "w", "")
	dir, git := agentGit(t, e, "w")
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-q", "-m", "first")
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("brand\nnew\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	away := fileontest.Place(t, dir)
	setWorktree := func(p string) {
		if _, err := e.DB.Exec("UPDATE agent_state SET worktree = ? WHERE agent = ?", p, teamtest.Key(t, e.Home, "w")); err != nil {
			t.Fatal(err)
		}
	}
	setWorktree(fileontest.Root)
	diff := diffOf(t, e, fileontest.Root)

	whole := diff(map[string]any{})
	if d := whole["diff"].(string); !strings.Contains(d, "+++ b/b.txt") || !strings.Contains(d, "+brand") || away.Files.Load() == 0 {
		t.Fatalf("the untracked file there:\n%s", d)
	}
	if rows := whole["files"].([]any); len(rows) != 1 || rows[0].(map[string]any)["added"] != int64(2) {
		t.Fatalf("its count: %v", rows)
	}
	if one := diff(map[string]any{"file": "b.txt"}); !strings.Contains(one["diff"].(string), "+brand") {
		t.Fatalf("the file's own diff there:\n%v", one["diff"])
	}
	var re *rpc.Error
	if _, err := e.worktreeDiff(nil, map[string]any{"path": fileontest.Root, "file": "out/hosts"}); !errors.As(err, &re) || re.Data["field"] != "file" {
		t.Fatalf("a link there: %v", err)
	}

	setWorktree(fileontest.Off)
	if _, err := e.worktreeDiff(nil, map[string]any{"path": fileontest.Off}); !errors.As(err, &re) || re.Message != fileontest.Offline {
		t.Fatalf("a worktree on a machine offline: %v", err)
	}
}
