package taskwrites

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRemoteNonCurrentDecisionHasNoChange(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "old work")
	e.commit(1)
	e.task(2)
	sha := e.git("rev-parse", "HEAD")
	execArgs(t, e.d, "UPDATE tasks SET expects = 'decision' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO nodes(id, joined_at) VALUES('runner', 1)")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2) ON CONFLICT(agent) DO UPDATE SET current_task = 2", e.worker)
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "t1", SHA: sha})
	params := map[string]any{"task": json.Number("1"), "request_id": "decision", "evidence": "a decision"}
	if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.done", params); err != nil {
		t.Fatalf("decision without change: %v", err)
	}
	if count(t, e.d, "SELECT COUNT(*) FROM task_changes WHERE task_id = 1") != 0 {
		t.Fatal("the decision recorded a branch")
	}
}

func TestRemoteNonCurrentLanderHandoffRequiresStart(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.task(2)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2) ON CONFLICT(agent) DO UPDATE SET current_task = 2", e.worker)
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "t2", SHA: e.git("rev-parse", "HEAD")})
	params := map[string]any{"task": json.Number("1"), "to": e.lander, "note": "finished", "request_id": "lander"}
	if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.handoff", params); err == nil || !strings.Contains(err.Error(), "hl task start T1") {
		t.Fatalf("non-current handoff: %v", err)
	}
	withoutWork := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner"})
	params["request_id"] = "no-worktree"
	if _, err := server.DispatchContext(withoutWork, server.AgentCaller(e.worker), "hl", "", "task.handoff", params); err == nil || !strings.Contains(err.Error(), "hl task start T1") {
		t.Fatalf("non-current handoff without worktree: %v", err)
	}
}

func TestRemoteNonCurrentPassBackDoesNotRecordAChange(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "old work")
	e.commit(1)
	e.task(2)
	execArgs(t, e.d, "UPDATE tasks SET opened_by = ? WHERE id = 1", e.checker)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 2) ON CONFLICT(agent) DO UPDATE SET current_task = 2", e.worker)
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "t1", SHA: e.git("rev-parse", "HEAD")})
	params := map[string]any{"task": json.Number("1"), "to": e.checker, "note": "returned", "request_id": "pass-back"}
	if _, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.handoff", params); err != nil {
		t.Fatalf("pass-back without change: %v", err)
	}
	if count(t, e.d, "SELECT COUNT(*) FROM task_branches WHERE task_id = 1") != 0 || count(t, e.d, "SELECT COUNT(*) FROM task_changes WHERE task_id = 1") != 0 {
		t.Fatal("the pass-back recorded a branch or change")
	}
}

func TestRemotePassRefusesWorkReportedAfterTheRead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	pass, err := noRecordedWork(e.d, 1)
	if err != nil || pass == nil {
		t.Fatalf("initial pass: %+v %v", pass, err)
	}
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(e.d, 1, claim, "runner", e.worker, e.repo, "new-work"); err != nil {
		t.Fatal(err)
	}
	if err := pass.check(e.d, 1); err == nil || !strings.Contains(err.Error(), "work changed") {
		t.Fatalf("new work did not stop the pass: %v", err)
	}
}

func TestRemotePassChecksWorkPinnedBeforeTheMove(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	baseline := e.git("rev-parse", "HEAD")
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(e.d, 1, claim, baseline, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(e.d, 1, claim, baseline, 2); err != nil {
		t.Fatal(err)
	}
	execArgs(t, e.d, "UPDATE tasks SET claim = 1 WHERE id = 1")
	pass, err := noRecordedWork(e.d, 1)
	if err != nil || pass == nil {
		t.Fatalf("baseline pin should allow a pass: %+v %v", pass, err)
	}
	execArgs(t, e.d, "UPDATE task_refs SET started_at = 3 WHERE task = 1 AND claim = 1")
	pass, err = noRecordedWork(e.d, 1)
	if err != nil || pass == nil {
		t.Fatalf("started claim with a baseline pin: %+v %v", pass, err)
	}
	e.edit("go/a.go", 0, 1, "pinned work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	execArgs(t, e.d, "UPDATE task_refs SET sha = ? WHERE task = 1 AND claim = 0", sha)
	if err := pass.check(e.d, 1); err == nil || !strings.Contains(err.Error(), "work changed") {
		t.Fatalf("changed pin did not stop the pass: %v", err)
	}
	if pass, err := noRecordedWork(e.d, 1); err != nil || pass != nil {
		t.Fatalf("a pin with unlanded work allowed a pass: %+v %v", pass, err)
	}
	if err := workrefs.NoteCopied(e.d, 1, 1, baseline, e.repo, 4); err != nil {
		t.Fatal(err)
	}
	if pass, err := noRecordedWork(e.d, 1); err != nil || pass != nil {
		t.Fatalf("a baseline report hid the older work pin: %+v %v", pass, err)
	}
	if copy, err := noWorkFinish(e.d, 1, "runner"); err != nil || copy != nil {
		t.Fatalf("a runner without a SHA ignored the older work pin: %+v %v", copy, err)
	}
}

func TestRemotePassKeepsCarriedEditsAfterABaselineReport(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	baseline := e.git("rev-parse", "HEAD")
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(e.d, 1, claim, baseline, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(e.d, 1, claim, baseline, 2); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteEdits(e.d, 1, claim, "snapshot"); err != nil {
		t.Fatal(err)
	}
	execArgs(t, e.d, "UPDATE tasks SET claim = 1 WHERE id = 1")
	claim, _, _, _, err = workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	execArgs(t, e.d, "UPDATE task_refs SET started_at = 3 WHERE task = 1 AND claim = 1")
	if err := workrefs.NoteCopied(e.d, 1, claim, baseline, e.repo, 4); err != nil {
		t.Fatal(err)
	}
	if pass, err := noRecordedWork(e.d, 1); err != nil || pass != nil {
		t.Fatalf("baseline report lost carried edits: %+v %v", pass, err)
	}
	e.git("checkout", "-q", "main")
	e.edit("go/a.go", 0, 1, "new baseline")
	e.commit(1)
	newBaseline := e.git("rev-parse", "HEAD")
	if err := workrefs.NoteCopied(e.d, 1, claim, newBaseline, e.repo, 5); err != nil {
		t.Fatal(err)
	}
	if pass, err := noRecordedWork(e.d, 1); err != nil || pass != nil {
		t.Fatalf("new baseline lost carried edits: %+v %v", pass, err)
	}
}

func TestRemoteFinishCannotPublishAnotherTasksHead(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "first task")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.recordHead(1)
	e.task(2)
	copy := &finishCopy{repo: e.repo, branch: "t1", sha: sha}
	found, err := readFinishCopy(e.d, e.worker, 2, nil, "", copy)
	if err != nil {
		t.Fatal(err)
	}
	if err := found.otherWorkRefusal(e.d, 2); err == nil || !strings.Contains(err.Error(), "recorded for T1") {
		t.Fatalf("another task's head: %v", err)
	}
}

func TestRemoteFinishCannotPublishAMergeOfAnotherTasksWork(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "first task")
	e.commit(1)
	e.git("branch", "side")
	e.git("commit", "-q", "--allow-empty", "-m", "main work")
	e.git("checkout", "-q", "side")
	e.git("commit", "-q", "--allow-empty", "-m", "side work")
	e.git("checkout", "-q", "t1")
	e.git("merge", "-q", "--no-ff", "side", "-m", "merge")
	sha := e.git("rev-parse", "HEAD")
	commits, err := gitrun.Unlanded(e.repo, sha)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RecordTaskChange(e.d, db.RecordedChange{Task: 1, Repo: e.repo, Tip: sha, Commits: commits}, 1); err != nil {
		t.Fatal(err)
	}
	e.task(2)
	copy := &finishCopy{repo: e.repo, sha: sha}
	found, err := readFinishCopy(e.d, e.worker, 2, nil, "", copy)
	if err != nil {
		t.Fatal(err)
	}
	if err := found.otherWorkRefusal(e.d, 2); err == nil || !strings.Contains(err.Error(), "recorded for T1") {
		t.Fatalf("merge of another task's work: %v", err)
	}
}

func TestRemoteDecisionDoesNotClaimWorkUntilItsFinish(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "old work")
	e.commit(1)
	e.recordHead(1)
	old := e.git("rev-parse", "HEAD")
	e.task(2)
	e.edit("go/a.go", 0, 1, "new work")
	e.commit(2)
	sha := e.git("rev-parse", "HEAD")
	copy := &finishCopy{repo: e.repo, branch: "t2", sha: sha}
	const noAnswers = false
	decision, readErr, refused := readDone(e.d, e.home, e.worker, 1, "", map[string]any{}, noAnswers, DoneIn{Words: "decision"}, copy)
	if readErr != nil || refused != nil || decision.names || len(decision.commits) != 0 {
		t.Fatalf("decision claimed work: %+v %v %v", decision, readErr, refused)
	}
	otherCommit := DoneIn{Commit: old, looked: &shaLook{commitFull: old}}
	named, readErr, refused := readDone(e.d, e.home, e.worker, 1, "", map[string]any{}, noAnswers, otherCommit, copy)
	if readErr != nil || refused != nil || named.names || len(named.commits) != 0 {
		t.Fatalf("a different named commit claimed the current head: %+v %v %v", named, readErr, refused)
	}
	tx, err := e.d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := decision.keepDone(tx, 1); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	before, err := db.TaskChangeOf(e.d, 1)
	if err != nil || before == nil || before.Tip != old {
		t.Fatalf("decision changed the old record: %+v %v", before, err)
	}
	screen, err := finishScreen(e.d, e.home, e.worker, 2, e.lander, map[string]any{}, copy)
	if err != nil || screen.found.change.Tip != sha {
		t.Fatalf("the other task could not claim its work: %+v %v", screen.found, err)
	}
	tx, err = e.d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := screen.found.keep(tx, 2); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	claim, _, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteReported(e.d, 1, claim, "runner", e.worker, e.repo, sha); err != nil {
		t.Fatal(err)
	}
	recorded, err := db.TaskChangeOf(e.d, 2)
	if err != nil || recorded == nil || recorded.Tip != sha {
		t.Fatalf("late report changed the finish: %+v %v", recorded, err)
	}
	if _, err := finishScreen(e.d, e.home, e.worker, 1, e.lander, map[string]any{}, copy); err == nil || !strings.Contains(err.Error(), "recorded for T2") {
		t.Fatalf("old task could send its old version or the other work: %v", err)
	}
}

func TestRemoteFinishUsesItsLastOwnCommitBelowAnotherTask(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "first work")
	e.commit(1)
	own := e.git("rev-parse", "HEAD")
	e.recordHead(1)
	e.task(2)
	e.git("checkout", "-q", "t1")
	e.edit("go/a.go", 0, 1, "later work")
	e.commit(2)
	head := e.git("rev-parse", "HEAD")
	e.recordHead(2)
	copy := &finishCopy{repo: e.repo, branch: "t1", sha: head}
	screen, err := finishScreen(e.d, e.home, e.worker, 1, e.lander, map[string]any{}, copy)
	if err != nil || screen.found.change.Tip != own {
		t.Fatalf("mixed work tip = %q, want %q: %v", screen.found.change.Tip, own, err)
	}
	execArgs(t, e.d, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(1, ?, 't1', ?, 1)", e.repo, head)
	if err := copy.publish(e.d, 1, screen.found.change.Tip); err != nil {
		t.Fatal(err)
	}
	if got := e.git("rev-parse", "t1"); got != head {
		t.Fatalf("rewound the other task's branch to %s", got)
	}
	if note := landNote(screen, 1, ""); !strings.Contains(note, "Branch t1 is at "+head+", past this task's last commit") || !strings.Contains(note, "not the branch") {
		t.Fatalf("missing mixed-branch instruction: %s", note)
	}
	local, err := finishScreen(e.d, e.home, e.worker, 1, e.lander, map[string]any{}, nil)
	if err != nil || !strings.Contains(landNote(local, 1, ""), "Branch t1 is at "+head+", past this task's last commit") {
		t.Fatalf("local finish omitted the same instruction: %v %s", err, landNote(local, 1, ""))
	}
	copy.branch = "new-work"
	if err := copy.publish(e.d, 1, own); err != nil {
		t.Fatal(err)
	}
	if got := e.git("rev-parse", "new-work"); got != own {
		t.Fatalf("new branch = %s, want %s", got, own)
	}
	execArgs(t, e.d, "INSERT INTO task_branches(task_id, repo, branch, tip, at) VALUES(1, ?, 'new-work', ?, 1)", e.repo, own)
	e.git("checkout", "-q", "--detach", own)
	e.edit("go/a.go", 0, 1, "more own work")
	e.commit(1)
	next := e.git("rev-parse", "HEAD")
	if err := copy.publish(e.d, 1, next); err != nil {
		t.Fatalf("next finish could not advance the branch: %v", err)
	}
	if got := e.git("rev-parse", "new-work"); got != next {
		t.Fatalf("advanced branch = %s, want %s", got, next)
	}
}

func TestFinishRechecksCommitClaimsBeforeRecording(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.edit("go/a.go", 0, 1, "work")
	e.commit(1)
	sha := e.git("rev-parse", "HEAD")
	e.task(2)
	copy := &finishCopy{repo: e.repo, branch: "t1", sha: sha}
	screen, err := finishScreen(e.d, e.home, e.worker, 2, e.lander, map[string]any{}, copy)
	if err != nil || len(screen.found.commits) == 0 {
		t.Fatalf("read before another finish: %+v %v", screen.found, err)
	}
	e.git("checkout", "-q", "t1")
	e.recordHead(1)
	if err := screen.found.checkCommitClaims(e.d, 2); err == nil || !strings.Contains(err.Error(), "recorded for T1") {
		t.Fatalf("a concurrent claim was not refused: %v", err)
	}
}

func TestRemoteFinishRechecksTheTaskAndClaimBeforeWriting(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	sha := e.git("rev-parse", "HEAD")
	execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	claim, ref, _, _, err := workrefs.Current(e.d, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1); err != nil {
		t.Fatal(err)
	}
	copy := &finishCopy{repo: e.repo, sha: sha, node: "runner", ref: ref, claim: claim}
	if err := copy.checkCurrent(e.d, e.worker, 1); err != nil {
		t.Fatalf("current claim: %v", err)
	}
	execArgs(t, e.d, "UPDATE tasks SET claim = claim + 1 WHERE id = 1")
	if err := copy.checkCurrent(e.d, e.worker, 1); err == nil || !strings.Contains(err.Error(), "copied work changed") {
		t.Fatalf("moved claim: %v", err)
	}
	execArgs(t, e.d, "UPDATE agent_state SET current_task = NULL WHERE agent = ?", e.worker)
	if err := copy.checkCurrent(e.d, e.worker, 1); err == nil || !strings.Contains(err.Error(), "no longer your current task") {
		t.Fatalf("changed current task: %v", err)
	}
}

func TestRemoteFinishDoesNotUseHeadForAnotherNamedBranch(t *testing.T) {
	e := newScreenEnv(t)
	e.task(1)
	e.task(2)
	execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
	server := writesServer(e.worker, e.d, e.home, e.tell)
	ctx := rpc.WithForwardWork(context.Background(), rpc.ForwardWork{Node: "runner", Branch: "t2", SHA: e.git("rev-parse", "HEAD")})
	params := map[string]any{"task": json.Number("1"), "branch": "t1", "evidence": "finished", "request_id": "different-branch"}
	_, err := server.DispatchContext(ctx, server.AgentCaller(e.worker), "hl", "", "task.done", params)
	if err == nil || !strings.Contains(err.Error(), "branch t1 is not checked out") {
		t.Fatalf("different named branch: %v", err)
	}
}
