package taskwrites

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

type blockingTeller struct {
	*fakeTeller
	entered, resume chan struct{}
}

func TestBroughtFinishFencesClaimAndDeviceButNotHead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	copy := &finishCopy{claim: claim, node: "runner", sha: "named", repo: e.repo, brought: true}
	if err := workrefs.NoteCopied(e.d, 1, claim, "another-head", "another-folder", 1); err != nil {
		t.Fatal(err)
	}
	if err := copy.checkCurrent(e.d, e.worker, 1); err != nil {
		t.Fatalf("HEAD changed: %v", err)
	}
	execArgs(t, e.d, "UPDATE tasks SET claim = claim + 1 WHERE id = 1")
	if err := copy.checkCurrent(e.d, e.worker, 1); err == nil {
		t.Fatal("changed claim accepted")
	}
}

func TestBroughtFinishRejectsClaimChangedDuringCopy(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "runner work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "t1")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', '{\"task_id\":1}')", e.worker)
	server := rpc.NewServer(auth{e.worker}, "x", 1, "local", func(string, ...any) {})
	server.DB = e.d
	Register(server, e.home, e.tell, nil, nil, func(_ context.Context, _, _, _ string, _, _ int64, _ string) (string, error) {
		execArgs(t, e.d, "UPDATE tasks SET claim = claim + 1 WHERE id = 1")
		return e.repo, nil
	})
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "alternate", SHA: sha, Repo: "/runner/repo"})
	_, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.handoff", map[string]any{"task": json.Number("1"), "to": e.lander, "note": "built", "branch": "alternate", "request_id": "claim-changed"})
	if err == nil {
		t.Fatal("handoff accepted the old claim")
	}
	if got := e.git("branch", "--list", "alternate"); got != "" {
		t.Fatalf("branch left after refusal: %s", got)
	}
}

func (teller *blockingTeller) TaskAsk(_ *sql.Tx, _ AskReq) (*Asked, error) {
	close(teller.entered)
	<-teller.resume
	return nil, errors.New("ask failed")
}

func TestRunnerFinishReadsTheClaimCopy(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "runner work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "t1")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', '{\"task_id\":1}')", e.worker)
	claim, ref, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.git("update-ref", ref, sha)
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	srv := writesServer(e.worker, e.d, e.home, e.tell)
	call := func(work rpc.ForwardWork, request string) error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		ctx = rpc.WithForwardWork(ctx, work)
		_, err := srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.handoff", map[string]any{"task": json.Number("1"), "to": e.lander, "note": "built", "request_id": request})
		return err
	}
	if err := call(rpc.ForwardWork{Node: "runner", Branch: "new-branch", SHA: strings.Repeat("1", len(sha))}, "behind"); err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("behind: %v", err)
	}
	if got := e.git("branch", "--list", "new-branch"); got != "" {
		t.Fatalf("created branch while behind: %s", got)
	}
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "new-branch", SHA: sha})
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{"task": json.Number("1"), "request_id": "invalid", "evidence": strings.Repeat("1", len(sha))})
	if err == nil {
		t.Fatal("invalid done was accepted")
	}
	if got := e.git("branch", "--list", "new-branch"); got != "" {
		t.Fatalf("ref remained after refusal: %s", got)
	}
	e.tell.deny = "not allowed"
	if err := call(rpc.ForwardWork{Node: "runner", Branch: "new-branch", SHA: sha}, "denied"); err == nil {
		t.Fatal("denied handoff was accepted")
	}
	if got := e.git("rev-parse", "refs/heads/new-branch"); got != sha {
		t.Fatalf("committed refusal lost its branch: %s", got)
	}
	kept, err := db.TaskChangeOf(e.d, 1)
	if err != nil || kept == nil || kept.Tip != sha {
		t.Fatalf("committed refusal lost its change: %+v %v", kept, err)
	}
	e.git("checkout", "-q", "-b", "amend-work", "new-branch")
	e.edit("go/a.go", 0, 1, "amended runner work")
	e.git("commit", "-q", "--amend", "-m", "amended work")
	sha = e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "amend-work")
	e.git("update-ref", ref, sha)
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 2); err != nil {
		t.Fatal(err)
	}
	e.tell.deny = ""
	if err := call(rpc.ForwardWork{Node: "runner", Branch: "new-branch", SHA: sha}, "ready"); err != nil {
		t.Fatal(err)
	}
	if got := e.git("rev-parse", "refs/heads/new-branch"); got != sha {
		t.Fatalf("branch %s, want %s", got, sha)
	}
	recorded, err := db.TaskChangeOf(e.d, 1)
	if err != nil || recorded == nil || recorded.Tip != sha || recorded.Branch != "new-branch" {
		t.Fatalf("recorded %+v: %v", recorded, err)
	}
}

func TestAFinishSaysWhyTheCommitIsNotCopied(t *testing.T) {
	e := newScreenEnv(t)
	sha := e.git("rev-parse", "HEAD")
	ref := "refs/handline/work/1-0"
	e.git("update-ref", ref, sha)
	held := workrefs.Row{Ref: ref, SHA: sha, Folder: e.repo}
	if why := notCopied(sha, held); why != "" {
		t.Fatalf("a held copy: %q", why)
	}
	other := strings.Repeat("1", len(sha))
	for name, c := range map[string]struct {
		sha  string
		held workrefs.Row
		want string
	}{
		"no commit named":    {"", held, "the finish names no commit: try again"},
		"nothing copied":     {sha, workrefs.Row{Ref: ref}, "its commits are not copied yet: try again"},
		"no folder recorded": {sha, workrefs.Row{Ref: ref, SHA: sha}, "its commits are not copied yet: try again"},
		"another commit":     {other, held, "the copy is at " + sha[:10] + " and this finish at " + other[:10] + ": try again"},
		"ref gone":           {sha, workrefs.Row{Ref: ref + "-gone", SHA: sha, Folder: e.repo}, "is gone from the workspace repository: make a new commit"},
	} {
		if why := notCopied(c.sha, c.held); !strings.Contains(why, c.want) {
			t.Errorf("%s: %q, want %q", name, why, c.want)
		}
	}
}

func TestRunnerWithoutARepositoryCanFinishWords(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', '{\"task_id\":1}')", e.worker)
	srv := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner"})
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(e.d, 1, claim, "runner", e.worker, e.repo, strings.Repeat("a", 40)); err != nil {
		t.Fatal(err)
	}
	if err := (&finishCopy{node: "runner", noWork: true}).checkCurrent(e.d, e.worker, 1); err == nil || !strings.Contains(err.Error(), "copied work changed") {
		t.Fatalf("a report arriving during a no-work finish was not fenced: %v", err)
	}
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{"task": json.Number("1"), "request_id": "pending", "evidence": "decision"})
	if err == nil || !strings.Contains(err.Error(), "finish names no commit") {
		t.Fatalf("a report without a finishing sha was accepted: %v", err)
	}
	execArgs(t, e.d, "UPDATE task_refs SET reported_sha = '' WHERE task = 1 AND claim = ?", claim)
	if err := workrefs.NoteCopied(e.d, 1, claim, e.git("rev-parse", "HEAD"), e.repo, 2); err != nil {
		t.Fatal(err)
	}
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{"task": json.Number("1"), "request_id": "copied", "evidence": "decision"})
	if err == nil || !strings.Contains(err.Error(), "finish names no commit") {
		t.Fatalf("a copied commit without a finishing sha was accepted: %v", err)
	}
	execArgs(t, e.d, "UPDATE task_refs SET sha = '', folder = '' WHERE task = 1 AND claim = ?", claim)
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{"task": json.Number("1"), "request_id": "words", "evidence": "decision"})
	if err != nil {
		t.Fatal(err)
	}
	change, err := db.TaskChangeOf(e.d, 1)
	if err != nil || change != nil {
		t.Fatalf("no repository recorded a change: %+v %v", change, err)
	}
}

func TestRunnerBranchBelongsToItsRecordedTask(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "old work")
	e.commit(1)
	old := e.git("rev-parse", "HEAD")
	e.edit("go/a.go", 0, 1, "amended work")
	e.git("commit", "-q", "--amend", "-m", "amended")
	sha := e.git("rev-parse", "HEAD")
	e.git("branch", "shared", old)
	copy := &finishCopy{repo: e.repo, branch: "shared", sha: sha}
	if err := copy.publish(e.d, 1, sha); err == nil {
		t.Fatal("unrecorded branch accepted")
	}
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'other', ?, 'gp', 1)", e.worker)
	execArgs(t, e.d, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(2, ?, 'shared', ?, 1)", e.repo, old)
	if err := copy.publish(e.d, 1, sha); err == nil {
		t.Fatal("another task's branch accepted")
	}
	if got := e.git("rev-parse", "shared"); got != old {
		t.Fatalf("branch moved to %s", got)
	}
	execArgs(t, e.d, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(1, ?, 'shared', ?, 1)", e.repo, old)
	if err := copy.publish(e.d, 1, sha); err != nil {
		t.Fatal(err)
	}
	if got := e.git("rev-parse", "shared"); got != sha {
		t.Fatalf("own branch is %s, want %s", got, sha)
	}
	copy.undo()
	if got := e.git("rev-parse", "shared"); got != old {
		t.Fatalf("undo is %s, want %s", got, old)
	}
}

func TestLocalFinishIgnoresWorkParameter(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "local work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	srv := writesServer(e.worker, e.d, e.home, e.tell)
	_, err := srv.DispatchContext(context.Background(), srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{
		"task": json.Number("1"), "request_id": "local", "evidence": "finished", "branch": "t1",
		"work": map[string]any{"branch": "forged", "sha": strings.Repeat("1", len(sha))},
	})
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := db.TaskChangeOf(e.d, 1)
	if err != nil || recorded == nil || recorded.Tip != sha || recorded.Branch != "t1" {
		t.Fatalf("recorded %+v: %v", recorded, err)
	}
}

func TestWorkspaceOnAnotherRunnerRefusesThirdDeviceFinish(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner-a', 1), ('runner-b', 1)")
	workspace, err := team.WorkspaceOfAgent(e.d, e.worker)
	if err != nil {
		t.Fatal(err)
	}
	execArgs(t, e.d, "UPDATE workspaces SET machine = 'runner-b' WHERE id = ?", workspace)
	site, err := team.SiteOf(e.d, workspace)
	if err != nil || site.Machine != "runner-b" {
		t.Fatalf("workspace site %+v: %v", site, err)
	}
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner-a' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	srv := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner-a", Branch: "t1", SHA: sha})
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{
		"task": json.Number("1"), "request_id": "remote-workspace", "evidence": "finished", "branch": "t1",
	})
	if err == nil || !strings.Contains(err.Error(), "workspace is on runner-b and your session is on runner-a") {
		t.Fatalf("third-device finish: %v", err)
	}
}

func TestRunnerDoneRecordsCopiedWork(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.recordHead(1)
	old := e.git("rev-parse", "HEAD")
	e.git("branch", "runner-branch", old)
	execArgs(t, e.d, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(1, ?, 'runner-branch', ?, 1)", e.repo, old)
	e.edit("go/a.go", 0, 1, "runner work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "t1")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', '{\"task_id\":1}')", e.worker)
	claim, ref, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	e.git("update-ref", ref, sha)
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	srv := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "runner-branch", SHA: sha})
	_, err = srv.DispatchContext(ctx, srv.AgentCaller(e.worker), "hl", "", "task.done", map[string]any{
		"task": json.Number("1"), "request_id": "runner-done", "evidence": "finished", "branch": "runner-branch",
	})
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := db.TaskChangeOf(e.d, 1)
	if err != nil || recorded == nil || recorded.Tip != sha || recorded.Branch != "runner-branch" {
		t.Fatalf("recorded %+v: %v", recorded, err)
	}
	if got := e.git("rev-parse", "refs/heads/runner-branch"); got != sha {
		t.Fatalf("branch %s, want %s", got, sha)
	}
}

func TestCopiedWorkReadFailureRefusesFinish(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	broken := &finishCopy{repo: e.repo, sha: "missing", branch: "work"}
	const noAnswers = false
	_, _, refused := readDone(e.d, e.home, e.worker, 1, "", map[string]any{}, noAnswers, DoneIn{}, broken)
	if refused == nil {
		t.Fatal("done accepted a copied change it could not read")
	}
	if _, err := finishScreen(e.d, e.home, e.worker, 1, e.lander, map[string]any{}, broken); err == nil {
		t.Fatal("handoff accepted a copied change it could not read")
	}
	if _, err := finishScreen(e.d, e.home, e.worker, 1, e.checker, map[string]any{}, broken); err == nil {
		t.Fatal("handoff of the tip accepted a copied change it could not read")
	}
	broken.repo = filepath.Join(e.repo, "missing")
	if _, _, refused := readDone(e.d, e.home, e.worker, 1, "", map[string]any{}, noAnswers, DoneIn{}, broken); refused == nil {
		t.Fatal("done accepted a missing copied repository")
	}
}

func TestConcurrentRunnerFinishesKeepTheSuccessfulBranch(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "runner work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.git("checkout", "-q", "main")
	e.git("branch", "-D", "t1")
	otherWorktree := filepath.Join(t.TempDir(), "other")
	e.git("worktree", "add", "-q", "--detach", otherWorktree, "main")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, delivered_at, device) VALUES(2, 'other', ?, 'gp', 1, 100, 'runner')", e.checker)
	for index, agent := range []string{e.worker, e.checker} {
		task := int64(index + 1)
		execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, ?) ON CONFLICT(agent) DO UPDATE SET current_task = excluded.current_task", agent, task)
		execArgs(t, e.d, "INSERT INTO events(ts, agent, kind, payload) VALUES(1, ?, 'task_start', json_object('task_id', ?))", agent, task)
		claim, ref, _, _, err := workrefs.Current(e.d, task)
		if err != nil {
			t.Fatal(err)
		}
		e.git("update-ref", ref, sha)
		repo := e.repo
		if index == 1 {
			repo = otherWorktree
		}
		if err := workrefs.NoteCopied(e.d, task, claim, sha, repo, 1); err != nil {
			t.Fatal(err)
		}
	}
	block := &blockingTeller{fakeTeller: e.tell, entered: make(chan struct{}), resume: make(chan struct{})}
	first := writesServer(e.worker, e.d, e.home, block)
	second := writesServer(e.checker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "shared", SHA: sha})
	firstDone := make(chan error, 1)
	go func() {
		_, err := first.DispatchContext(ctx, first.AgentCaller(e.worker), "hl", "", "task.handoff", map[string]any{"task": json.Number("1"), "to": e.lander, "note": "work", "request_id": "first"})
		firstDone <- err
	}()
	select {
	case <-block.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("first finish did not reach its transaction")
	}
	secondDone := make(chan error, 1)
	go func() {
		_, err := second.DispatchContext(ctx, second.AgentCaller(e.checker), "hl", "", "task.done", map[string]any{"task": json.Number("2"), "evidence": "finished", "branch": "shared", "request_id": "second"})
		secondDone <- err
	}()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		branchLocks.Lock()
		lock := branchLocks.held[gitrun.CommonDir(e.repo)+"\x00shared"]
		waiting := lock != nil && lock.users == 2
		branchLocks.Unlock()
		if waiting {
			break
		}
		select {
		case err := <-secondDone:
			close(block.resume)
			t.Fatalf("second finish returned before the branch lock: %v", err)
		default:
		}
		if time.Now().After(end) {
			close(block.resume)
			t.Fatal("second finish did not wait for the first")
		}
	}
	close(block.resume)
	if err := <-firstDone; err == nil {
		t.Fatal("first finish was not refused")
	}
	if err := <-secondDone; err != nil {
		t.Fatal(err)
	}
	if got := e.git("rev-parse", "refs/heads/shared"); got != sha {
		t.Fatalf("branch %s, want %s", got, sha)
	}
	recorded, err := db.TaskChangeOf(e.d, 2)
	if err != nil || recorded == nil || recorded.Tip != sha || recorded.Branch != "shared" {
		t.Fatalf("second change %+v: %v", recorded, err)
	}
}

func TestARefusedRunnerFinishSaysWhatToDo(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1), ('other', 1)")
	says := func(kept, want string) {
		t.Helper()
		if err := elsewhereRefusal(e.d, 1, kept, "runner"); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("kept on %q: %v, want %q", kept, err, want)
		}
	}
	says("", "hl task start T"+"1")
	execArgs(t, e.d, "UPDATE tasks SET device = 'other' WHERE id = 1")
	says("other", "try again")
	execArgs(t, e.d, "UPDATE tasks SET device_by = 'p1' WHERE id = 1")
	says("other", "a person keeps")
	execArgs(t, e.d, "UPDATE tasks SET claim = 1 WHERE id = 1")
	says("other", "end your turn")
}
