package clustertest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
)

func TestClosedHandoffRefsAreCleanedWhenEachRunnerConnects(t *testing.T) {
	c := Start(t, Opts{Runners: 2})
	q := board(t, c)
	for _, runner := range c.Runners {
		if err := runner.Stop(); err != nil {
			t.Fatal(err)
		}
	}
	root := t.TempDir()
	original := filepath.Join(root, "original")
	if err := os.MkdirAll(original, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, original, "init", "-q", "-b", "main")
	if out := gitrun.Run(original, "commit", "-q", "--allow-empty", "-m", "base"); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	sha := strings.TrimSpace(gitrun.Run(original, "rev-parse", "HEAD").Stdout)
	if _, err := q.Exec("INSERT INTO workspaces(id,name,folder,created_at,machine) VALUES(90,'work',?,1,?)", original, joined.NodeIDOf(c.Master.Home)); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id,title,owner,opened_by,created_at,done_evidence,done_at) VALUES(9001,'closed','a1','p1',1,'done',2)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO tasks(id,title,owner,opened_by,created_at) VALUES(9002,'open','a1','p1',1)"); err != nil {
		t.Fatal(err)
	}
	folders := make([]string, len(c.Runners))
	for i, runner := range c.Runners {
		folders[i] = filepath.Join(root, runner.Name)
		gitIn(t, root, "clone", "-q", original, folders[i])
		for _, ref := range []string{"refs/handline/handoff/9001", "refs/handline/handoff/9002"} {
			gitIn(t, folders[i], "update-ref", ref, sha)
		}
		mapping, _ := json.Marshal(map[string]string{original: folders[i]})
		if _, err := q.Exec("INSERT INTO workspace_copies(workspace,node,folders,copied_at) VALUES(90,?,?,1)", joined.NodeIDOf(runner.Home), string(mapping)); err != nil {
			t.Fatal(err)
		}
	}
	has := func(folder, ref string) bool {
		return gitrun.RunTimeout(folder, time.Second, "show-ref", "--verify", "--quiet", ref).RC == 0
	}
	closed, open := "refs/handline/handoff/9001", "refs/handline/handoff/9002"
	if err := c.Runners[0].Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the connected runner to remove its closed ref", func() bool { return !has(folders[0], closed) })
	if !has(folders[1], closed) || !has(folders[0], open) {
		t.Fatal("an offline or open ref was removed")
	}
	if err := c.Runners[1].Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the returning runner to remove its closed ref", func() bool { return !has(folders[1], closed) })
	if !has(folders[1], open) {
		t.Fatal("an open ref was removed")
	}
}
