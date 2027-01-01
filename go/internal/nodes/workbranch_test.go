package nodes

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

func handoffRepo(t *testing.T) (repo, tip string) {
	t.Helper()
	repo = t.TempDir()
	run := func(args ...string) string {
		out := gitrun.Run(repo, append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
		if out.RC != 0 {
			t.Fatalf("git %v: %s", args, out.Stderr)
		}
		return strings.TrimSpace(out.Stdout)
	}
	run("init", "-q", "-b", "work")
	if err := os.WriteFile(filepath.Join(repo, "f"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("add", "f")
	run("commit", "-q", "-m", "x")
	return repo, run("rev-parse", "HEAD")
}

// The main computer sends exactly the tip a handoff recorded, to the machine its task's acting agent is placed on, while the task is open.
func TestTheHandedOffBranchGoesOnlyToTheMachineOfItsAgent(t *testing.T) {
	r := registry(t)
	repo, tip := handoffRepo(t)
	if _, err := r.DB.Exec("INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(1, ?, 'work', ?, 1)", repo, tip); err != nil {
		t.Fatal(err)
	}
	ask := map[string]any{"handoff_task": json.Number("1"), "tip": tip}
	answer, err := r.workBranch("n1", ask)
	if got, ok := answer.(workbundle.Answer); err != nil || !ok || got.SHA != tip {
		t.Fatalf("the agent's machine: %+v %v", answer, err)
	}
	if gitrun.Run(repo, "show-ref", "--verify", "--quiet", workbundle.HandoffRef(1)).RC == 0 {
		t.Fatal("temporary export ref stayed after serving")
	}
	if _, err := r.workBranch("n2", ask); err == nil {
		t.Fatal("a machine that does not hold the agent was sent the branch")
	}
	stale := map[string]any{"handoff_task": json.Number("1"), "tip": strings.Repeat("a", 40)}
	if _, err := r.workBranch("n1", stale); err == nil {
		t.Fatal("a tip the handoff did not record was sent")
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET done_evidence = 'done', done_at = 2 WHERE id = 1")
	if _, err := r.workBranch("n1", ask); err == nil {
		t.Fatal("a closed task's branch was sent")
	}
}

func TestHandoffExportRefGoesAfterEveryPieceEvenWhenTransferStops(t *testing.T) {
	r := registry(t)
	repo, _ := handoffRepo(t)
	data := make([]byte, 2*workbundle.Chunk)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "large"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if out := gitrun.Run(repo, "add", "large"); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	if out := gitrun.Run(repo, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "-m", "large"); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	tip := strings.TrimSpace(gitrun.Run(repo, "rev-parse", "HEAD").Stdout)
	storetest.Exec(t, r.DB, "INSERT INTO task_branches(task_id,repo,branch,tip,at) VALUES(1,?,'work',?,1)", repo, tip)
	ask := map[string]any{"handoff_task": json.Number("1"), "tip": tip}
	answer, err := r.workBranch("n1", ask)
	if err != nil || answer.(workbundle.Answer).Size <= workbundle.Chunk {
		t.Fatalf("first piece: %+v %v", answer, err)
	}
	if gitrun.Run(repo, "show-ref", "--verify", "--quiet", workbundle.HandoffRef(1)).RC == 0 {
		t.Fatal("export ref remained after an interrupted transfer")
	}
	ask["offset"] = json.Number(fmt.Sprint(workbundle.Chunk))
	if _, err := r.workBranch("n1", ask); err != nil {
		t.Fatal(err)
	}
	if gitrun.Run(repo, "show-ref", "--verify", "--quiet", workbundle.HandoffRef(1)).RC == 0 {
		t.Fatal("export ref remained after a later piece")
	}
}
