package chatwrites

import (
	"os"
	"path/filepath"
	"testing"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
)

// founderDecision is an open decision task of the founder's with body as its card, and tag on it when given.
func founderDecision(t *testing.T, r *rig, from, body, tag string) int64 {
	t.Helper()
	card := r.request(from, "human", body)
	tid, err := dbpkg.NewTask(r.db, "decide", actor.OwnerKey, actor.OwnerKey, 0, dbpkg.DefaultPriority, "decision", 0, "")
	if err != nil || dbpkg.LinkRequest(r.db, tid, card) != nil {
		t.Fatal(err)
	}
	if tag != "" {
		if _, err := r.db.Exec("INSERT INTO task_tags(task_id, tag) VALUES(?, ?)", tid, tag); err != nil {
			t.Fatal(err)
		}
	}
	return tid
}

// decideWith is the founder deciding tid with words, committed.
func decideWith(t *testing.T, r *rig, tid int64, words string) {
	t.Helper()
	tx, err := r.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	res, err := decide(r.env, r.env, tx, tid, "p1", words, nil)
	if err != nil || !res.OK {
		t.Fatalf("%+v %v", res, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	res.Tell()
	if r.count("SELECT COUNT(*) FROM tasks WHERE id = ? AND done_evidence = ?", tid, words) != 1 {
		t.Fatal("the task closes with the founder's words as they are")
	}
}

// "force" on a task worded like a worktree question removes nothing: the worktree and its uncommitted file stay.
func TestTypedForceRemovesNoWorktree(t *testing.T) {
	r := newRig(t)
	base, _ := filepath.EvalSymlinks(t.TempDir())
	main, path := filepath.Join(base, "main"), filepath.Join(base, "bobs")
	if err := os.MkdirAll(main, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][]string{{"init", "-q", "-b", "main"}, {"commit", "-q", "--allow-empty", "-m", "start"}, {"worktree", "add", "-q", "-b", "bobs", path}} {
		if out := gitrun.Run(main, append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, c...)...); out.RC != 0 {
			t.Fatalf("git %v: %s", c, out.Stderr)
		}
	}
	left := filepath.Join(path, "left.txt")
	if err := os.WriteFile(left, []byte("work"), 0o644); err != nil {
		t.Fatal(err)
	}
	tid := founderDecision(t, r, "human", "Remove bob's worktree?\n\nPath: "+path+"\n\nMember: bob", "worktree-removal")
	decideWith(t, r, tid, "force")
	if _, err := os.Stat(left); err != nil {
		t.Fatalf("a typed force removed the worktree: %v", err)
	}
}
