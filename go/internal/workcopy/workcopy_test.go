package workcopy

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

func TestRunnerEditsArePulledUnderTheirPrivateRef(t *testing.T) {
	r := newRig(t)
	head := git(t, r.wt, "rev-parse", "HEAD")
	if err := os.WriteFile(filepath.Join(r.wt, "edit"), []byte("work"), 0o644); err != nil {
		t.Fatal(err)
	}
	snapshot, err := workbundle.CaptureEdits(context.Background(), r.wt, head, r.task, r.claim)
	if err != nil || snapshot.SHA == "" {
		t.Fatalf("snapshot %+v: %v", snapshot, err)
	}
	if err := workrefs.NoteCopied(r.db, r.task, r.claim, head, r.main, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, head); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.db, r.task)
	if err != nil {
		t.Fatal(err)
	}
	git(t, r.main, "update-ref", row.Ref, head)
	export := workbundle.ExportRef(row.Task, row.Claim)
	git(t, r.wt, "update-ref", export, snapshot.SHA)
	defer git(t, r.wt, "update-ref", "-d", export)
	p := &Puller{DB: r.db, Dir: t.TempDir()}
	call := func(_ string, _ string, params map[string]any, _ time.Duration) (map[string]any, error) {
		answer, err := workbundle.Serve(t.TempDir(), "a1", r.wt, export, params["have"].([]string), params["offset"].(int64))
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal(answer)
		var out map[string]any
		err = json.Unmarshal(data, &out)
		return out, err
	}
	if err := p.PullEditsLocked(row, snapshot.SHA, time.Now().Add(time.Minute), call); err != nil {
		t.Fatal(err)
	}
	if got := git(t, r.main, "rev-parse", workrefs.EditsRef(row.Task, row.Claim)); got != snapshot.SHA {
		t.Fatalf("edits ref %s", got)
	}
	if got := git(t, r.main, "rev-parse", row.Ref); got != head {
		t.Fatalf("claim changed to %s", got)
	}
	if err := p.PullEditsLocked(row, snapshot.SHA, time.Now().Add(-time.Second), call); err == nil {
		t.Fatal("expired transfer succeeded")
	}
}

func TestALocalCommitHookCannotCopyAnUnstartedMovedClaim(t *testing.T) {
	r := newRig(t)
	if _, err := db.AddEventAt(r.db, 1, "a1", "task_begin", db.KV{K: "task_id", V: r.task}); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(r.db, r.task, 0, "pinned", r.main, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(r.db, r.task, 0, "pinned", 2); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1, device = 'm0' WHERE id = ?", r.task)
	if _, _, _, _, err := workrefs.Current(r.db, r.task); err != nil {
		t.Fatal(err)
	}
	if err := KeepLocalLocked(r.db, "a1", r.task, 1, "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.db, r.task)
	if err != nil {
		t.Fatal(err)
	}
	if row.SHA != "" {
		t.Fatalf("copied an unstarted claim: %+v", row)
	}
}

func TestLocalCommitKeepsTheTaskOnItsDevice(t *testing.T) {
	for _, chosen := range []bool{false, true} {
		t.Run(fmt.Sprintf("chosen=%v", chosen), func(t *testing.T) {
			r := newRig(t)
			if chosen {
				storetest.Exec(t, r.db, "UPDATE tasks SET device = 'r1', device_by = 'p1' WHERE id = ?", r.task)
				storetest.Exec(t, r.db, "UPDATE agent_state SET terminal = 'pane', node = 'm0' WHERE agent = 'a1'")
			} else {
				storetest.Exec(t, r.db, "UPDATE tasks SET device = NULL WHERE id = ?", r.task)
			}
			sha := commit(t, r.main, "local")
			if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
				t.Fatal(err)
			}
			if got := r.heldSHA(t); got != sha {
				t.Fatalf("copy = %q, want %q", got, sha)
			}
			var device string
			if err := r.db.QueryRow("SELECT device FROM tasks WHERE id = ?", r.task).Scan(&device); err != nil {
				t.Fatal(err)
			}
			want := "m0"
			if chosen {
				want = "r1"
			}
			if device != want {
				t.Fatalf("device = %q, want %q", device, want)
			}
		})
	}
}

func TestMoveCopyDoesNotPlaceTheTask(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET device = NULL WHERE id = ?", r.task)
	commit(t, r.main, "local")
	if err := KeepLocalLocked(r.db, "a1", r.task, r.claim, "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	var device sql.NullString
	if err := r.db.QueryRow("SELECT device FROM tasks WHERE id = ?", r.task).Scan(&device); err != nil {
		t.Fatal(err)
	}
	if device.Valid {
		t.Fatalf("the move copy placed the task on %q", device.String)
	}
}

func TestFinishedTasksKeepTheirOwnClaimRefsWhenTheAgentChangesBranches(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET device = 'm0' WHERE id = ?", r.task)
	first := commit(t, r.main, "first task")
	if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done', done_at = 2 WHERE id = ?", r.task)
	storetest.Exec(t, r.db, "INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(2, 'second', 'a1', 'p1', 3, 'm0')")
	storetest.Exec(t, r.db, "UPDATE agent_state SET current_task = 2 WHERE agent = 'a1'")
	if _, err := db.AddEventAt(r.db, 3, "a1", "task_begin", db.KV{K: "task_id", V: 2}); err != nil {
		t.Fatal(err)
	}
	git(t, r.main, "switch", "-q", "-c", "second")
	second := commit(t, r.main, "second task")
	if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	_, secondRef, _, _, err := workrefs.Current(r.db, 2)
	if err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done', done_at = 4 WHERE id = 2")
	if got := git(t, r.main, "rev-parse", r.ref); got != first {
		t.Fatalf("first task claim = %s, want %s", got, first)
	}
	if got := git(t, r.main, "rev-parse", secondRef); got != second {
		t.Fatalf("second task claim = %s, want %s", got, second)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out := gitrun.Run(dir, append([]string{"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if out.RC != 0 {
		t.Fatalf("git %v in %s: %s", args, dir, out.Stderr)
	}
	return strings.TrimSpace(out.Stdout)
}

func commit(t *testing.T, dir, file string) string {
	t.Helper()
	git(t, dir, "commit", "-q", "--allow-empty", "-m", "work on "+file)
	return git(t, dir, "rev-parse", "HEAD")
}

// rig is a main computer (its clone of a remote, the workspace's own folder) and a runner (its own clone, mapped as the workspace's copy
// there, and a linked worktree its agent a1 works in), with a task of agent a1 open and a claim record for it.
type rig struct {
	db               *sql.DB
	remote           string
	main, theirs, wt string
	task, claim      int64
	ref              string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root := t.TempDir()
	r := &rig{remote: filepath.Join(root, "remote.git"), main: filepath.Join(root, "main"), theirs: filepath.Join(root, "runner-copy"), wt: filepath.Join(root, "runner-wt")}
	git(t, root, "init", "-q", "--bare", "-b", "main", r.remote)
	git(t, root, "clone", "-q", r.remote, r.main)
	commit(t, r.main, "base")
	git(t, r.main, "push", "-q", "origin", "HEAD:main")
	git(t, root, "clone", "-q", r.remote, r.theirs)
	git(t, r.theirs, "worktree", "add", "-q", "-b", "work", r.wt)
	d, err := store.Open(filepath.Join(root, "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	r.db = d
	storetest.Exec(t, d, "INSERT INTO workspaces(id, name, folder, added_folders, created_at, origins) VALUES(1, 'shop', ?, '[]', 1, '{}')", r.main)
	for _, q := range []sqltext.SQL{
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'work', 'a1', 'p1', 1, 'r1')",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 1)",
	} {
		storetest.Exec(t, d, q)
	}
	if _, err := db.AddEventAt(d, 1, "a1", "task_begin", db.KV{K: "task_id", V: 1}); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, d, "INSERT INTO workspace_copies(workspace, node, folders, copied_at) VALUES(1, 'r1', ?, 1)", `{"`+r.main+`":"`+r.theirs+`"}`)
	r.task = 1
	r.claim, r.ref, _, _, err = workrefs.Current(d, 1)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *rig) heldSHA(t *testing.T) string {
	t.Helper()
	var sha string
	if err := r.db.QueryRow("SELECT sha FROM task_refs WHERE task = ? AND claim = ?", r.task, r.claim).Scan(&sha); err != nil {
		t.Fatal(err)
	}
	return sha
}

func TestAQueuedPullCannotWriteAfterTheClaimMoves(t *testing.T) {
	r := newRig(t)
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	row := workrefs.Row{Task: r.task, Claim: r.claim, Ref: r.ref, ReportedAgent: "a1", ReportedNode: "r1", ReportedDir: r.theirs}
	release := LockTask(r.task)
	finished := make(chan error, 1)
	go func() { finished <- p.Pull(row) }()
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = claim + 1 WHERE id = ?", r.task)
	release()
	if err := <-finished; err == nil {
		t.Fatal("a closed claim was copied")
	}
	if calls.Load() != 0 {
		t.Fatal("the closed claim was read from the runner")
	}
	if sha := r.heldSHA(t); sha != "" {
		t.Fatalf("the closed claim was changed to %s", sha)
	}
}

func TestAnExplicitPullCopiesTheCurrentHeadEvenWhenTheReportIsOlder(t *testing.T) {
	r := newRig(t)
	old := commit(t, r.wt, "old")
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	row := workrefs.Row{Task: r.task, Claim: r.claim, Ref: r.ref, ReportedAgent: "a1", ReportedNode: "r1", ReportedDir: r.theirs, ReportedSHA: old}
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	newest := commit(t, r.wt, "new")
	row.SHA = old
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	if got := r.heldSHA(t); got != newest {
		t.Fatalf("copied %s, want current head %s", got, newest)
	}
}

func TestExactPullCopiesTheReportedCommitInsteadOfTheLaterHead(t *testing.T) {
	r := newRig(t)
	reported := commit(t, r.wt, "reported")
	commit(t, r.wt, "other task")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, reported); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.db, r.task)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	ref := workbundle.ExportRef(row.Task, row.Claim)
	git(t, r.wt, "update-ref", ref, reported)
	p.Call = func(_ string, _ string, params map[string]any) (map[string]any, error) {
		if params["exact"] != reported {
			t.Fatalf("requested commit %v", params["exact"])
		}
		answer, err := workbundle.Serve(t.TempDir(), "a1", r.wt, ref, params["have"].([]string), params["offset"].(int64))
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal(answer)
		var out map[string]any
		_ = json.Unmarshal(data, &out)
		return out, nil
	}
	if err := p.PullExactLocked(row); err != nil {
		t.Fatal(err)
	}
	if got := r.heldSHA(t); got != reported {
		t.Fatalf("copied %s, want %s", got, reported)
	}
}

func TestRemoteWorkspaceCommitsAreKeptInMirror(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE workspaces SET machine = 'r1', folder = ? WHERE id = 1", r.theirs)
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	first := commit(t, r.wt, "one")
	row := workrefs.Row{Task: r.task, Claim: r.claim, Ref: r.ref, ReportedAgent: "a1", ReportedNode: "r1", ReportedDir: r.theirs, ReportedSHA: first}
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	var folder, held string
	if err := r.db.QueryRow("SELECT folder, sha FROM task_refs WHERE task = ? AND claim = ?", r.task, r.claim).Scan(&folder, &held); err != nil {
		t.Fatal(err)
	}
	if folder != workbundle.MirrorRepo(p.Home) || held != first || git(t, folder, "rev-parse", r.ref) != first {
		t.Fatalf("copy: %s %s", folder, held)
	}
	second := commit(t, r.wt, "two")
	call := p.Call
	p.Call = func(node, method string, params map[string]any) (map[string]any, error) {
		if !containsCommit(params["have"].([]string), first) {
			t.Fatal("mirror ref was not offered as a prerequisite")
		}
		return call(node, method, params)
	}
	row.ReportedSHA = second
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	if got := git(t, folder, "rev-parse", r.ref); got != second || r.heldSHA(t) != second {
		t.Fatalf("second copy: %s", got)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'x' WHERE id = 1")
	if err := RemoveClosed(r.db, p.Home, time.Unix(3100, 0), nil); err != nil {
		t.Fatal(err)
	}
	if gitrun.Run(folder, "rev-parse", "--verify", "--quiet", r.ref).RC == 0 {
		t.Fatal("closed ref remains")
	}
}

func TestLocalCommitClearsTheOldRemoteReport(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET device = 'm0' WHERE id = ?", r.task)
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, "old-remote"); err != nil {
		t.Fatal(err)
	}
	if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	pending, err := workrefs.Pending(r.db)
	if err != nil || len(pending) != 0 {
		t.Fatalf("old report remains pending: %+v, %v", pending, err)
	}
}

func TestQueuedRemotePullDoesNotOverwriteANewerLocalCommit(t *testing.T) {
	r := newRig(t)
	remote := commit(t, r.wt, "remote")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, remote); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.db, r.task)
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	release := LockTask(r.task)
	done := make(chan struct{})
	go func() { p.run(row, &try{}, "link"); close(done) }()
	storetest.Exec(t, r.db, "UPDATE tasks SET device = 'm0' WHERE id = ?", r.task)
	local := commit(t, r.main, "local")
	if err := KeepLocalLocked(r.db, "a1", r.task, r.claim, "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	release()
	<-done
	if calls.Load() != 0 || r.heldSHA(t) != local {
		t.Fatalf("stale pull ran %d times; held %s", calls.Load(), r.heldSHA(t))
	}
}

func TestChangedReportWithSameCommitIsRetried(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.wt, "remote")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, sha); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "INSERT INTO workspace_copies(workspace, node, folders, copied_at) VALUES(1, 'r2', ?, 1)", `{"`+r.main+`":"`+r.theirs+`"}`)
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	release := LockTask(r.task)
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r2", "a1", r.theirs, sha); err != nil {
		t.Fatal(err)
	}
	release()
	settle(t, p)
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, p)
	if got := r.heldSHA(t); got != sha {
		t.Fatalf("changed report was not copied: %q", got)
	}
}

func TestPullAfterWorkspaceMovesOffersOnlyTheDestinationRefs(t *testing.T) {
	r := newRig(t)
	first := commit(t, r.wt, "one")
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	row := workrefs.Row{Task: r.task, Claim: r.claim, Ref: r.ref, ReportedAgent: "a1", ReportedNode: "r1", ReportedDir: r.theirs, ReportedSHA: first}
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE workspaces SET machine = 'r1', folder = ? WHERE id = 1", r.theirs)
	row.SHA = first
	row.ReportedSHA = commit(t, r.wt, "two")
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	var folder string
	if err := r.db.QueryRow("SELECT folder FROM task_refs WHERE task = ? AND claim = ?", r.task, r.claim).Scan(&folder); err != nil {
		t.Fatal(err)
	}
	if folder != workbundle.MirrorRepo(p.Home) || git(t, folder, "rev-parse", r.ref) != row.ReportedSHA {
		t.Fatal("the new mirror did not keep the commit")
	}
}

func TestClosingRemovesMirrorAndLocalRefsAfterWorkspaceReturns(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE workspaces SET machine = 'r1', folder = ? WHERE id = 1", r.theirs)
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	row := workrefs.Row{Task: r.task, Claim: r.claim, Ref: r.ref, ReportedAgent: "a1", ReportedNode: "r1", ReportedDir: r.theirs, ReportedSHA: commit(t, r.wt, "one")}
	if err := p.Pull(row); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET device = 'm0' WHERE id = ?", r.task)
	if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'x' WHERE id = ?", r.task)
	if err := RemoveClosed(r.db, p.Home, time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	for _, repo := range []string{r.main, workbundle.MirrorRepo(p.Home)} {
		if gitrun.Run(repo, "rev-parse", "--verify", "--quiet", r.ref).RC == 0 {
			t.Fatalf("ref remains in %s", repo)
		}
	}
}

func TestPreserveFoldersCopiesEveryClaimBeforeRemoval(t *testing.T) {
	r := newRig(t)
	first := commit(t, r.main, "one")
	git(t, r.main, "update-ref", r.ref, first)
	if err := workrefs.NoteCopied(r.db, r.task, r.claim, first, r.main, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(r.db, r.task, r.claim, first, 2); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1 WHERE id = ?", r.task)
	_, ref, _, _, err := workrefs.Current(r.db, r.task)
	if err != nil {
		t.Fatal(err)
	}
	second := commit(t, r.main, "two")
	git(t, r.main, "update-ref", ref, second)
	if err := workrefs.NoteCopied(r.db, r.task, 1, second, r.main, 3); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := PreserveFolders(r.db, home, []string{r.main}, nil); err != nil {
		t.Fatal(err)
	}
	mirror := workbundle.MirrorRepo(home)
	for claim, want := range []string{first, second} {
		var folder, claimRef string
		if err := r.db.QueryRow("SELECT folder, ref FROM task_refs WHERE task = ? AND claim = ?", r.task, claim).Scan(&folder, &claimRef); err != nil {
			t.Fatal(err)
		}
		if folder != mirror || git(t, mirror, "rev-parse", claimRef) != want {
			t.Fatalf("claim %d not preserved", claim)
		}
	}
}

func containsCommit(commits []string, want string) bool {
	for _, commit := range commits {
		if commit == want {
			return true
		}
	}
	return false
}

func TestLocalHookAfterAMoveDoesNotWriteTheNewClaim(t *testing.T) {
	r := newRig(t)
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1, device = 'r1' WHERE id = ?", r.task)
	if err := KeepLocal(r.db, "a1", "m0", r.main, r.main, time.Now()); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := r.db.QueryRow("SELECT COUNT(*) FROM task_refs WHERE task = ? AND claim = 1", r.task).Scan(&count); err != nil || count != 0 {
		t.Fatalf("late local hook made a copy: %d %v", count, err)
	}
}

// noRemoteRefs fails when the remote holds anything of a claim: nothing of a task's own is pushed.
func (r *rig) noRemoteRefs(t *testing.T) {
	t.Helper()
	if out := git(t, r.main, "ls-remote", "origin"); strings.Contains(out, "refs/handline") || strings.Contains(out, "work") {
		t.Fatalf("the remote holds work of a task: %s", out)
	}
}

// puller is the main computer's, whose runner answers a pull as a runner does (workbundle.Serve of its worktree), through JSON as a link would.
func (r *rig) puller(t *testing.T, reach string, calls *atomic.Int32) *Puller {
	return &Puller{DB: r.db, Self: "m0", Home: t.TempDir(), Dir: t.TempDir(), Link: func(string) any { return "link" }, Now: func() time.Time { return time.Unix(2000, 0) },
		Reach: func(string) string { return reach },
		Call: func(node, method string, p map[string]any) (map[string]any, error) {
			calls.Add(1)
			rev := "HEAD"
			if sha, _ := p["rescue"].(string); sha != "" { // a taken-back session's work is served from its rescue branch
				rev = "refs/heads/rescue/a1"
			}
			a, err := workbundle.Serve(t.TempDir(), "a1", r.wt, rev, p["have"].([]string), p["offset"].(int64))
			if err != nil {
				return nil, err
			}
			b, _ := json.Marshal(a)
			var m map[string]any
			_ = json.Unmarshal(b, &m)
			return m, nil
		}}
}

func settle(t *testing.T, p *Puller) {
	t.Helper()
	busy := func() bool {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, tr := range p.tries {
			if tr.running {
				return true
			}
		}
		return false
	}
	for range 1000 {
		if !busy() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("a pull never ended")
}

// A commit a runner reports reaches the main computer's local ref of the claim over a direct link, in the repository of the workspace's
// own folder, and only what the main computer lacks is sent; over the relay nothing is asked, and the pull is made once a direct link
// comes. Nothing reaches the remote.
func TestARunnersCommitReachesTheMainComputersClaimRefOverADirectLinkOnly(t *testing.T) {
	r := newRig(t)
	first := commit(t, r.wt, "one")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, first); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	relayed := r.puller(t, "it is reached over the relay", &calls)
	if err := relayed.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, relayed)
	if calls.Load() != 0 || r.heldSHA(t) != "" || gitrun.Run(r.main, "rev-parse", "--verify", "--quiet", r.ref).RC == 0 {
		t.Fatalf("something was pulled over the relay: %d calls, held %q", calls.Load(), r.heldSHA(t))
	}
	direct := r.puller(t, "", &calls)
	if err := direct.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, direct)
	if got := git(t, r.main, "rev-parse", r.ref); got != first || r.heldSHA(t) != first {
		t.Fatalf("the claim ref is %q and the record %q, want %q", got, r.heldSHA(t), first)
	}
	asked := calls.Load()
	if err := direct.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, direct)
	if calls.Load() != asked {
		t.Fatal("a report already held was pulled again")
	}
	second := commit(t, r.wt, "two")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, second); err != nil {
		t.Fatal(err)
	}
	if err := direct.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, direct)
	if got := git(t, r.main, "rev-parse", r.ref); got != second || r.heldSHA(t) != second {
		t.Fatalf("the second commit did not follow: %q, record %q", got, r.heldSHA(t))
	}
	if out := git(t, r.main, "log", "--format=%H", "main.."+r.ref); strings.Count(out, "\n") != 1 { // the two commits of the claim, nothing of the base twice
		t.Fatalf("the claim holds %q", out)
	}
	r.noRemoteRefs(t)
}

func TestAFailedPullIsTriedAgainAfterAWaitThatDoubles(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.wt, "one")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, sha); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	ok := p.Call
	var down atomic.Bool
	down.Store(true)
	p.Call = func(node, method string, q map[string]any) (map[string]any, error) {
		if down.Load() {
			calls.Add(1)
			return nil, sql.ErrConnDone
		}
		return ok(node, method, q)
	}
	clock := time.Unix(2000, 0)
	p.Now = func() time.Time { return clock }
	sweepAt := func(after time.Duration, want int32) {
		t.Helper()
		clock = time.Unix(2000, 0).Add(after)
		if err := p.Sweep(); err != nil {
			t.Fatal(err)
		}
		settle(t, p)
		if got := calls.Load(); got != want {
			t.Fatalf("at %s: %d calls, want %d", after, got, want)
		}
	}
	sweepAt(0, 1)
	sweepAt(retryFirst-time.Second, 1)
	sweepAt(retryFirst, 2)
	sweepAt(3*retryFirst-time.Second, 2)
	sweepAt(3*retryFirst, 3)
	down.Store(false)
	clock = clock.Add(retryMost)
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, p)
	if got := r.heldSHA(t); got != sha {
		t.Fatalf("the retry brought %q, want %q", got, sha)
	}
}

func TestAFailedPullIsTriedAgainWhenTheLinkIsReplaced(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.wt, "one")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, sha); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	ok := p.Call
	var down atomic.Bool
	down.Store(true)
	p.Call = func(node, method string, q map[string]any) (map[string]any, error) {
		if down.Load() {
			calls.Add(1)
			return nil, sql.ErrConnDone
		}
		return ok(node, method, q)
	}
	var link atomic.Value
	link.Store("one")
	p.Link = func(string) any { return link.Load() }
	for range 3 {
		if err := p.Sweep(); err != nil {
			t.Fatal(err)
		}
		settle(t, p)
	}
	if calls.Load() != 1 || r.heldSHA(t) != "" {
		t.Fatalf("a failed pull was tried again on the same link: %d calls", calls.Load())
	}
	down.Store(false)
	link.Store("two")
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, p)
	if r.heldSHA(t) != sha {
		t.Fatalf("a new link did not bring the pull: held %q", r.heldSHA(t))
	}
}

// A commit of an agent on the main computer is kept under its claim's local ref in the repository its worktree shares; the ref is never
// pushed, and a task that holds nothing keeps nothing.
func TestAMainComputerCommitIsKeptUnderItsClaimRef(t *testing.T) {
	r := newRig(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, r.main, "worktree", "add", "-q", "-b", "mine", wt)
	sha := commit(t, wt, "one")
	if err := KeepLocal(r.db, "a1", "", r.main, wt, time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	if got := git(t, r.main, "rev-parse", r.ref); got != sha || r.heldSHA(t) != sha {
		t.Fatalf("ref %q, record %q, want %q", got, r.heldSHA(t), sha)
	}
	if err := KeepLocal(r.db, "a2", "", r.main, wt, time.Unix(3000, 0)); err != nil { // an agent that holds no task
		t.Fatal(err)
	}
	r.noRemoteRefs(t)
	git(t, r.main, "worktree", "remove", "--force", wt)
	git(t, r.main, "branch", "-D", "mine")
	git(t, r.main, "gc", "-q", "--prune=now")
	if git(t, r.main, "cat-file", "-t", sha) != "commit" {
		t.Fatal("the commit did not outlive its worktree and branch")
	}
}

// A closed task's refs are deleted, from the repository and from the record, and a pass that finds nothing changes nothing.
func TestAClosedTasksRefIsRemoved(t *testing.T) {
	r := newRig(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, r.main, "worktree", "add", "-q", "-b", "mine", wt)
	commit(t, wt, "one")
	if err := KeepLocal(r.db, "a1", "", r.main, wt, time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	editsRef := workrefs.EditsRef(r.task, 0)
	git(t, r.main, "update-ref", editsRef, "HEAD")
	finishRef := workrefs.FinishRef(r.task, 0)
	git(t, r.main, "update-ref", finishRef, "HEAD")
	if err := RemoveClosed(r.db, t.TempDir(), time.Unix(3100, 0), nil); err != nil || gitrun.Run(r.main, "rev-parse", "--verify", "--quiet", r.ref).RC != 0 {
		t.Fatal("an open task's ref was removed", err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'x' WHERE id = 1")
	if err := RemoveClosed(r.db, t.TempDir(), time.Unix(3100, 0), nil); err != nil {
		t.Fatal(err)
	}
	if gitrun.Run(r.main, "rev-parse", "--verify", "--quiet", r.ref).RC == 0 || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", editsRef).RC == 0 || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", finishRef).RC == 0 || r.heldSHA(t) != "" {
		t.Fatalf("the closed task kept its ref: record %q", r.heldSHA(t))
	}
}

func TestEditsRefSurvivesWithdrawnStartsThenIsRemoved(t *testing.T) {
	r := newRig(t)
	sha := git(t, r.main, "rev-parse", "HEAD")
	if err := workrefs.NoteCopied(r.db, r.task, 0, sha, r.main, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(r.db, r.task, 0, sha, 2); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteEdits(r.db, r.task, 0, sha); err != nil {
		t.Fatal(err)
	}
	ref := workrefs.EditsRef(r.task, 0)
	git(t, r.main, "update-ref", ref, sha)
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1 WHERE id = ?", r.task)
	if _, _, _, _, err := workrefs.Current(r.db, r.task); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.db, "UPDATE task_refs SET started_at = 100 WHERE task = ? AND claim = 1", r.task)
	home := t.TempDir()
	if err := RemoveClosed(r.db, home, time.Unix(699, 0), nil); err != nil || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", ref).RC != 0 {
		t.Fatalf("edits removed too soon: %v", err)
	}
	if err := RemoveClosed(r.db, home, time.Unix(10000, 0), nil); err != nil || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", ref).RC != 0 {
		t.Fatalf("edits removed while open: %v", err)
	}
	storetest.Exec(t, r.db, "UPDATE task_refs SET started_at = NULL WHERE task = ? AND claim = 1", r.task)
	if pin, ok, err := workrefs.PinOwed(r.db, r.task); err != nil || !ok || pin.Edits != sha {
		t.Fatalf("withdrawn start: %+v %v %v", pin, ok, err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done' WHERE id = ?", r.task)
	if err := RemoveClosed(r.db, home, time.Unix(10001, 0), nil); err != nil || gitrun.Run(r.main, "show-ref", "--verify", "--quiet", ref).RC == 0 {
		t.Fatalf("closed edits not removed: %v", err)
	}
	var edits string
	if err := r.db.QueryRow("SELECT edits FROM task_refs WHERE task = ? AND claim = 0", r.task).Scan(&edits); err != nil || edits != "" {
		t.Fatalf("edits record %q: %v", edits, err)
	}
}

func TestFailedEditsRefCleanupCannotLeaveAReopenedTaskOwingIt(t *testing.T) {
	r := newRig(t)
	head := git(t, r.main, "rev-parse", "HEAD")
	other := commit(t, r.main, "other")
	if err := workrefs.NoteCopied(r.db, r.task, 0, head, r.main, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(r.db, r.task, 0, head, 2); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteEdits(r.db, r.task, 0, head); err != nil {
		t.Fatal(err)
	}
	git(t, r.main, "update-ref", workrefs.EditsRef(r.task, 0), other)
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = 1, done_evidence = 'done' WHERE id = ?", r.task)
	if err := RemoveClosed(r.db, t.TempDir(), time.Now(), nil); err == nil {
		t.Fatal("expected a changed ref to refuse deletion")
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = NULL WHERE id = ?", r.task)
	pin, owed, err := workrefs.PinOwed(r.db, r.task)
	if err != nil || !owed || pin.Edits != "" {
		t.Fatalf("reopened pin %+v, owed %v: %v", pin, owed, err)
	}
}

// A mirror holds the claim refs the main computer keeps, fetched as bundles, and drops the ones the main computer no longer lists.
func TestAMirrorHoldsTheClaimRefsAndDropsTheClosedOnes(t *testing.T) {
	r := newRig(t)
	wt := filepath.Join(t.TempDir(), "wt")
	git(t, r.main, "worktree", "add", "-q", "-b", "mine", wt)
	sha := commit(t, wt, "one")
	if err := KeepLocal(r.db, "a1", "", r.main, wt, time.Unix(3000, 0)); err != nil {
		t.Fatal(err)
	}
	mirror := workbundle.MirrorRepo(t.TempDir())
	scratch := t.TempDir()
	ask := func(ref string, have []string, offset int64) (workbundle.Answer, error) {
		held, err := workrefs.Held(r.db)
		if err != nil || len(held) != 1 || held[0].Ref != ref {
			t.Fatalf("asked for %q of %v: %v", ref, held, err)
		}
		return workbundle.Serve(t.TempDir(), "m1", held[0].Folder, ref, have, offset)
	}
	want := map[string]string{r.ref: sha}
	if err := workbundle.Mirror(mirror, scratch, workrefs.Prefix, want, ask); err != nil {
		t.Fatal(err)
	}
	if got := git(t, mirror, "rev-parse", r.ref); got != sha {
		t.Fatalf("the mirror holds %q, want %q", got, sha)
	}
	if err := workbundle.Mirror(mirror, scratch, workrefs.Prefix, map[string]string{}, ask); err != nil {
		t.Fatal(err)
	}
	if gitrun.Run(mirror, "rev-parse", "--verify", "--quiet", r.ref).RC == 0 {
		t.Fatal("the mirror kept a ref the main computer dropped")
	}
}

// The work of a session taken back reaches the claim's ref after the session is gone, the task moved to another claim and the agent holding
// it no more; nothing reaches the remote.
func TestARescueReachesItsClaimRefAfterTheSessionIsForgotten(t *testing.T) {
	r := newRig(t)
	rescued := commit(t, r.wt, "left behind")
	git(t, r.wt, "branch", "rescue/a1", rescued)
	storetest.Exec(t, r.db, "UPDATE task_refs SET closed_at = 1000 WHERE task = 1")
	storetest.Exec(t, r.db, "UPDATE tasks SET claim = claim + 1 WHERE id = 1")
	storetest.Exec(t, r.db, "UPDATE agent_state SET current_task = NULL WHERE agent = 'a1'")
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	p.Rescues = func() []Rescue {
		return []Rescue{{Task: r.task, Claim: r.claim, Node: "r1", Agent: "a1", Repo: r.theirs, SHA: rescued}}
	}
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, p)
	if got := git(t, r.main, "rev-parse", r.ref); got != rescued || r.heldSHA(t) != rescued {
		t.Fatalf("the claim ref is %q and the record %q, want %q", got, r.heldSHA(t), rescued)
	}
	asked := calls.Load()
	if err := p.Sweep(); err != nil {
		t.Fatal(err)
	}
	settle(t, p)
	if calls.Load() != asked {
		t.Fatal("a rescue already held was pulled again")
	}
	r.noRemoteRefs(t)
}
