package nodes

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAReportAndRescueCannotClaimATemporaryStart(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, claim) VALUES(7, 'work', 'a1', 'p1', 1, 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Start(r.DB, 7, 1, "a1", 2); err != nil {
		t.Fatal(err)
	}
	terminal := lock.TakeTerminal(r.Home, "a1")
	if terminal == nil {
		t.Fatal("terminal lock")
	}
	sha := strings.Repeat("a", 40)
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Handle: "old", Session: "old", Work: &runner.BeatWork{Repo: "/old", SHA: sha}})
	r.noteRescues(c, "n1", []runner.BeatRescue{{Agent: "a1", Session: "old", Repo: "/old", SHA: sha}})
	if err := workrefs.Unstart(r.DB, 7, 1, 2); err != nil {
		t.Fatal(err)
	}
	terminal.Release()
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != "" || row.SHA != "" || len(r.Rescues()) != 0 {
		t.Fatalf("temporary report: %+v rescues %+v %v", row, r.Rescues(), err)
	}
	needed, err := workrefs.NeedsStart(r.DB, 7)
	if err != nil || !needed {
		t.Fatalf("start: %v %v", needed, err)
	}
}

func TestRescueKeepsItsFirstClaimWhenTheNextTaskReports(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'one', 'a1', 'p1', 1), (8, 'two', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Session: "one", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}})
	rescue := []runner.BeatRescue{{Agent: "a1", Session: "one", Repo: "/repo", SHA: strings.Repeat("b", 40)}}
	r.noteRescues(c, "n1", rescue)
	storetest.Exec(t, r.DB, "UPDATE agent_state SET current_task = 8 WHERE agent = 'a1'")
	if _, err := db.AddEventAt(r.DB, 2, "a1", "task_begin", db.KV{K: "task_id", V: 8}); err != nil {
		t.Fatal(err)
	}
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Session: "two", Work: &runner.BeatWork{Repo: "/repo", SHA: strings.Repeat("c", 40)}})
	r.noteRescues(c, "n1", rescue)
	got := r.Rescues()
	if len(got) != 1 || got[0].Task != 7 {
		t.Fatalf("rescue moved claims: %+v", got)
	}
}

func TestABeatCannotReportWorkForAnUnstartedMovedClaim(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, claim) VALUES(7, 'work', 'a1', 'p1', 1, 0)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, err := workrefs.Current(r.DB, 7); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(r.DB, 7, 0, "pinned", "/repo", 1); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.Close(r.DB, 7, 0, "pinned", 2); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET claim = 1 WHERE id = 7")
	if _, _, _, _, err := workrefs.Current(r.DB, 7); err != nil {
		t.Fatal(err)
	}
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: strings.Repeat("a", 40)}})
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != "" {
		t.Fatalf("unstarted report: %+v %v", row, err)
	}
	if _, owed, err := workrefs.PinOwed(r.DB, 7); err != nil || !owed {
		t.Fatalf("pin owed %v: %v", owed, err)
	}
	rescued := runner.BeatRescue{Agent: "a1", Repo: "/runner/repo", SHA: strings.Repeat("b", 40)}
	if held := r.noteRescues(c, "n1", []runner.BeatRescue{rescued}); len(held) != 0 || len(r.Rescues()) != 0 {
		t.Fatalf("an unstarted task took the rescue: held %v queued %+v", held, r.Rescues())
	}
}

func TestRunnerReportsItsBaseAfterTheStartedTaskIsTold(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at, claim) VALUES(7, 'work', 'a1', 'p1', 1, 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if err := workrefs.Start(r.DB, 7, 1, "a1", 2); err != nil {
		t.Fatal(err)
	}
	session := runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: strings.Repeat("a", 40)}}
	notePlacedWork(t, r, c, session)
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != "" {
		t.Fatalf("report before delivery: %+v %v", row, err)
	}
	if _, err := db.AddEventAt(r.DB, 3, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	notePlacedWork(t, r, c, session)
	row, err = workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != session.Work.SHA {
		t.Fatalf("report after delivery: %+v %v", row, err)
	}
}

// The commits of open tasks go only to a shared machine, over a direct link that is not counted: the relay and held cellular data wait.
func TestWorkMirrorIsRefusedOverTheRelayAndCellularDataAndListsOverADirectLink(t *testing.T) {
	r := ownersRegistry(t)
	link := &rpc.Conn{Door: rpc.RelayDoor}
	r.links["n1"] = link
	r.beats["n1"] = heard{at: time.Now()}
	var refused *rpc.Error
	if _, err := r.workMirror(link, map[string]any{}); !errors.As(err, &refused) || refused.Data["gate"] != "relay" {
		t.Fatalf("over the relay: %v", err)
	}
	link = &rpc.Conn{Door: "10.0.0.2"}
	r.links["n1"] = link
	r.beats["n1"] = heard{at: time.Now(), beat: runner.Beat{Metered: true}}
	if _, err := r.workMirror(link, map[string]any{}); !errors.As(err, &refused) || refused.Data["gate"] != "cellular" {
		t.Fatalf("on cellular data: %v", err)
	}
	r.beats["n1"] = heard{at: time.Now()}
	got, err := r.workMirror(link, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if refs, ok := got.(map[string]any)["refs"].(map[string]string); !ok || len(refs) != 0 {
		t.Fatalf("the list: %#v", got)
	}
	if _, err := r.workMirror(link, map[string]any{"ref": "refs/handline/work/9-0"}); !errors.As(err, &refused) || refused.Data["gate"] != "ref" {
		t.Fatalf("a ref the main computer does not keep: %v", err)
	}
}

func TestClosedHandoffQuestionWorksForAnUnsharedRunnerOverRelay(t *testing.T) {
	r := registry(t)
	link := &rpc.Conn{Door: rpc.RelayDoor}
	r.links["n1"] = link
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id,title,owner,opened_by,created_at) VALUES(7,'open','a1','p1',1),(8,'closed','a1','p1',1)")
	storetest.Exec(t, r.DB, "UPDATE tasks SET done_evidence='done', done_at=2 WHERE id=8")
	var forgotten []int64
	r.HandoffClosed = func(task int64) { forgotten = append(forgotten, task) }
	answer, err := r.workMirror(link, map[string]any{"handoff_tasks": []any{json.Number("7"), json.Number("8"), json.Number("9")}})
	if err != nil {
		t.Fatal(err)
	}
	closed, ok := answer.(map[string]any)["closed"].([]int64)
	if !ok || !slices.Equal(closed, []int64{8, 9}) || !slices.Equal(forgotten, closed) {
		t.Fatalf("closed=%v forgotten=%v", closed, forgotten)
	}
}

// A session's report of its commit is kept for the task its agent holds, at that task's claim.
func TestABeatsWorkReportIsKeptForTheHeldTaskOnce(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	session := runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: sha}}
	notePlacedWork(t, r, c, session)
	pending, err := workrefs.Pending(r.DB)
	if err != nil || len(pending) != 1 || pending[0].ReportedSHA != sha || pending[0].ReportedNode != "n1" || pending[0].ReportedAgent != "a1" || pending[0].ReportedDir != "/runner/repo" {
		t.Fatalf("pending: %+v %v", pending, err)
	}
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: "not a sha"}})
	if pending, _ = workrefs.Pending(r.DB); len(pending) != 1 || pending[0].ReportedSHA != sha {
		t.Fatalf("a report that names no commit was kept: %+v", pending)
	}
}

// A machine that mirrors nothing reads the one ref of a task whose claim is placed on it (the commit that task moved with), never the list
// and never another task's ref, and not over the relay.
func TestWorkMirrorAnswersAMachineThatKeepsNoCopyOnlyForTheRefOfATaskPlacedOnIt(t *testing.T) {
	r := registry(t)
	repo := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "one"}} {
		if out := gitrun.RunTimeout(repo, time.Minute, args...); out.RC != 0 {
			t.Fatal(out.Stderr)
		}
	}
	sha := strings.TrimSpace(gitrun.RunTimeout(repo, time.Minute, "rev-parse", "HEAD").Stdout)
	ref := workrefs.Prefix + "1-1"
	if out := gitrun.RunTimeout(repo, time.Minute, "update-ref", ref, sha); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	editsRef := workrefs.EditsRef(1, 1)
	if out := gitrun.RunTimeout(repo, time.Minute, "update-ref", editsRef, sha); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	if _, err := r.DB.Exec("INSERT INTO task_refs(task, claim, ref, sha, folder, closed_at) VALUES(1, 1, ?, ?, ?, 1)", ref, sha, repo); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.DB, "INSERT INTO task_refs(task, claim, ref, sha, folder, closed_at) VALUES(1, 0, 'refs/handline/work/1-0', 'old', 'repo', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO task_refs(task, claim, ref, sha, folder) VALUES(1, 2, 'refs/handline/work/1-2', '', '')")
	storetest.Exec(t, r.DB, "UPDATE tasks SET claim = 2 WHERE id = 1")
	storetest.Exec(t, r.DB, "UPDATE task_refs SET edits = ? WHERE task = 1 AND claim = 1", sha)
	link := &rpc.Conn{Door: "10.0.0.2"}
	r.links["n1"] = link
	r.beats["n1"] = heard{at: time.Now()}
	var refused *rpc.Error
	if _, err := r.workMirror(link, map[string]any{}); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
		t.Fatalf("the list for a machine that keeps no copy: %v", err)
	}
	if _, err := r.workMirror(link, map[string]any{"ref": ref}); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
		t.Fatalf("a task not placed on it: %v", err)
	}
	if _, err := r.workMirror(link, map[string]any{"ref": editsRef}); !errors.As(err, &refused) || refused.Data["gate"] != "ref" {
		t.Fatalf("edits for a task not placed on it: %v", err)
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET device = 'n1' WHERE id = 1")
	if _, err := r.workMirror(link, map[string]any{"ref": workrefs.Prefix + "1-0"}); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
		t.Fatalf("an older claim: %v", err)
	}
	got, err := r.workMirror(link, map[string]any{"ref": ref})
	if err != nil {
		t.Fatalf("a task placed on it: %v", err)
	}
	if answer, ok := got.(workbundle.Answer); !ok || answer.SHA != sha {
		t.Fatalf("the answer: %#v", got)
	}
	if got, err := r.workMirror(link, map[string]any{"ref": editsRef}); err != nil || got.(workbundle.Answer).SHA != sha {
		t.Fatalf("edits for the placed task: %#v %v", got, err)
	}
	r.ShareOf = func(string) (Share, error) { return Share{Mode: "team"}, nil }
	listed, err := r.workMirror(link, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if _, found := listed.(map[string]any)["refs"].(map[string]string)[editsRef]; found {
		t.Fatal("private edits appeared in the mirror list")
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET device = 'n2' WHERE id = 1")
	if _, err := r.workMirror(link, map[string]any{"ref": editsRef}); !errors.As(err, &refused) || refused.Data["gate"] != "ref" {
		t.Fatalf("a shared machine took another device's edits: %v", err)
	}
	r.ShareOf = nil
	storetest.Exec(t, r.DB, "UPDATE tasks SET device = 'dev_n1' WHERE id = 1")
	if _, err := r.workMirror(link, map[string]any{"ref": ref}); err != nil {
		t.Fatalf("a task placed by its device id: %v", err)
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET device = 'n2' WHERE id = 1")
	if _, err := r.workMirror(link, map[string]any{"ref": ref}); !errors.As(err, &refused) || refused.Data["gate"] != "owner" {
		t.Fatalf("a task placed on another machine: %v", err)
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET device = 'n1' WHERE id = 1")
	relayed := &rpc.Conn{Door: rpc.RelayDoor}
	r.links["n1"] = relayed
	if _, err := r.workMirror(relayed, map[string]any{"ref": ref}); !errors.As(err, &refused) || refused.Data["gate"] != "relay" {
		t.Fatalf("over the relay: %v", err)
	}
}

// A runner the main computer cannot reach, or that cannot bring the commit, is waited for: the start's reason says what it waits on.
func TestWorkFetchOfAnUnreachableRunnerIsAWaitForADirectLink(t *testing.T) {
	r := registry(t)
	why := r.WorkFetch("n1", "/repo", workrefs.Prefix+"14-1", strings.Repeat("a", 40))
	if !hold.WaitingOnDevice(why) || !strings.Contains(why, "waiting for a direct link to the main computer to bring T14's commits") { // local-ref-ok: the wait's own words
		t.Fatalf("why = %q", why)
	}
}

// The work of a session taken back is kept for the claim its agent's work was last reported for, though the agent holds no task now; the
// machine is told to forget it once the main computer holds that commit under the claim's ref.
func TestARescueIsKeptForTheClaimItsWorkWasReportedForUntilTheCopyHoldsIt(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	first := strings.Repeat("a", 40)
	notePlacedWork(t, r, c, runner.BeatSession{Agent: "a1", Handle: "h1", Session: "one", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: first}})
	storetest.Exec(t, r.DB, "UPDATE agent_state SET current_task = NULL WHERE agent = 'a1'") // taken back: it holds nothing now
	rescued := strings.Repeat("b", 40)
	listed := []runner.BeatRescue{{Agent: "a1", Session: "one", Repo: "/runner/repo", SHA: rescued}, {Agent: "a1", Session: "one", Repo: "/runner/repo", SHA: "not a sha"}}
	if held := r.noteRescues(c, "n1", listed); len(held) != 0 {
		t.Fatalf("held before it was copied: %v", held)
	}
	got := r.Rescues()
	if len(got) != 1 || got[0].Task != 7 || got[0].SHA != rescued || got[0].Node != "n1" || got[0].Repo != "/runner/repo" {
		t.Fatalf("the rescues to copy: %+v", got)
	}
	if err := workrefs.NoteRescued(r.DB, got[0].Task, got[0].Claim, rescued, "/main/repo", 1); err != nil {
		t.Fatal(err)
	}
	if held := r.noteRescues(c, "n1", listed); len(held) != 1 || held[0] != (runner.HeldRescue{Session: "one", SHA: rescued}) || len(r.Rescues()) != 0 {
		t.Fatalf("after the copy: held %v, still to copy %+v", held, r.Rescues())
	}
	if held := r.noteRescues(c, "n1", nil); len(held) != 0 || len(r.Rescues()) != 0 {
		t.Fatalf("a machine that lists none: %v", held)
	}
}

func workReportConn(r *Registry) *rpc.Conn {
	c := &rpc.Conn{}
	r.links["n1"] = c
	return c
}

func notePlacedWork(t *testing.T, r *Registry, c *rpc.Conn, session runner.BeatSession) {
	t.Helper()
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES(?, 'n1', ?, 1, ?) ON CONFLICT(agent) DO UPDATE SET node=excluded.node, handle=excluded.handle, session=excluded.session", session.Agent, session.Handle, session.Session)
	r.noteWork(c, "n1", session)
}

func TestRescueUsesItsSessionEvenBeforeTheFirstReport(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'one', 'a1', 'p1', 1), (8, 'two', 'a1', 'p1', 1)")
	if err := nodesessions.SetClaim(r.DB, "first", "n1", "a1", 7, 0); err != nil {
		t.Fatal(err)
	}
	if err := nodesessions.SetClaim(r.DB, "second", "n1", "a1", 8, 0); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.DB, "UPDATE tasks SET claim = 1 WHERE id = 8")
	sha := strings.Repeat("a", 40)
	listed := []runner.BeatRescue{{Agent: "a1", Session: "second", Repo: "/repo", SHA: sha}}
	if held := r.noteRescues(c, "n1", listed); len(held) != 0 {
		t.Fatalf("unexpectedly held: %v", held)
	}
	got := r.Rescues()
	if len(got) != 1 || got[0].Task != 8 || got[0].Claim != 0 {
		t.Fatalf("wrong claim: %+v", got)
	}
	if held := r.noteRescues(c, "n1", []runner.BeatRescue{{Agent: "a1", Repo: "/repo", SHA: sha}}); len(held) != 0 || len(r.Rescues()) != 0 {
		t.Fatalf("unknown session: %v %+v", held, r.Rescues())
	}
}

func TestReplacedLinkCannotOverwriteWorkOrRescues(t *testing.T) {
	r := registry(t)
	old := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	if err := nodesessions.SetClaim(r.DB, "one", "n1", "a1", 7, 0); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('a1', 'n1', '', 1, 'one')")
	newSHA, oldSHA := strings.Repeat("a", 40), strings.Repeat("b", 40)
	ready, proceed, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		close(ready)
		<-proceed
		r.noteWork(old, "n1", runner.BeatSession{Agent: "a1", Session: "one", Work: &runner.BeatWork{Repo: "/repo", SHA: oldSHA}})
		r.noteRescues(old, "n1", []runner.BeatRescue{{Agent: "a1", Session: "one", Repo: "/repo", SHA: oldSHA}})
		close(done)
	}()
	<-ready
	newLink := &rpc.Conn{}
	r.mu.Lock()
	r.links["n1"] = newLink
	r.mu.Unlock()
	r.noteWork(newLink, "n1", runner.BeatSession{Agent: "a1", Session: "one", Work: &runner.BeatWork{Repo: "/repo", SHA: newSHA}})
	r.noteRescues(newLink, "n1", []runner.BeatRescue{{Agent: "a1", Session: "one", Repo: "/repo", SHA: newSHA}})
	close(proceed)
	<-done
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != newSHA {
		t.Fatalf("work: %+v %v", row, err)
	}
	got := r.Rescues()
	if len(got) != 1 || got[0].SHA != newSHA {
		t.Fatalf("rescues: %+v", got)
	}
}

func TestOpenSessionForANewTaskWaitsForItsReportBeforeRescuing(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'one', 'a1', 'p1', 1), (8, 'two', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('a1', 'n1', 'h', 1, 'same')")
	const setCurrent = true
	if err := db.SetCurrentTask(r.DB, "a1", 7, setCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	r.noteWork(c, "n1", runner.BeatSession{Agent: "a1", Handle: "h", Session: "same", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}})
	if err := db.SetCurrentTask(r.DB, "a1", 8, setCurrent); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEventAt(r.DB, 2, "a1", "task_begin", db.KV{K: "task_id", V: 8}); err != nil {
		t.Fatal(err)
	}
	rescue := []runner.BeatRescue{{Agent: "a1", Session: "same", Repo: "/repo", SHA: strings.Repeat("b", 40)}}
	if held := r.noteRescues(c, "n1", rescue); len(held) != 0 || len(r.Rescues()) != 0 {
		t.Fatalf("unreported task: %v %+v", held, r.Rescues())
	}
	r.noteWork(c, "n1", runner.BeatSession{Agent: "a1", Handle: "h", Session: "same", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}})
	r.noteRescues(c, "n1", rescue)
	if got := r.Rescues(); len(got) != 1 || got[0].Task != 8 {
		t.Fatalf("reported task: %+v", got)
	}
}

func TestWorkReportChecksCurrentPlacementInsideItsTransaction(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('a1', 'n1', 'h', 1, 'new')")
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	sha := strings.Repeat("a", 40)
	for _, report := range []runner.BeatSession{
		{Agent: "a1", Handle: "h", Session: "old", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}},
		{Agent: "a1", Handle: "other", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}},
	} {
		r.noteWork(c, "n1", report)
	}
	if _, _, _, _, err := workrefs.Current(r.DB, 7); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != "" {
		t.Fatalf("stale placement: %+v %v", row, err)
	}
	r.noteWork(c, "n1", runner.BeatSession{Agent: "a1", Handle: "h", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}})
	row, err = workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != sha {
		t.Fatalf("legacy matching handle: %+v %v", row, err)
	}
}

func TestWorkReportRetriesWhenTerminalIsBusy(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	storetest.Exec(t, r.DB, "INSERT INTO node_sessions(agent, node, handle, opened_at, session) VALUES('a1', 'n1', 'h', 1, 'one')")
	sha := strings.Repeat("a", 40)
	report := runner.BeatSession{Agent: "a1", Handle: "h", Session: "one", Work: &runner.BeatWork{Repo: "/repo", SHA: sha}}
	if again := r.noteWorks(c, "n1", []runner.BeatSession{report}); len(again) != 0 {
		t.Fatalf("unstarted task retries: %v", again)
	}
	if _, err := db.AddEventAt(r.DB, 1, "a1", "task_begin", db.KV{K: "task_id", V: 7}); err != nil {
		t.Fatal(err)
	}
	wrongHandle := report
	wrongHandle.Handle = "other"
	if again := r.noteWorks(c, "n1", []runner.BeatSession{wrongHandle}); len(again) != 0 {
		t.Fatalf("another session retries: %v", again)
	}
	storetest.Exec(t, r.DB, "UPDATE agent_state SET current_task = NULL WHERE agent = 'a1'")
	if again := r.noteWorks(c, "n1", []runner.BeatSession{report}); len(again) != 0 {
		t.Fatalf("no task retries: %v", again)
	}
	storetest.Exec(t, r.DB, "UPDATE agent_state SET current_task = 7 WHERE agent = 'a1'")
	terminal := lock.TakeTerminal(r.Home, "a1")
	if terminal == nil {
		t.Fatal("terminal lock")
	}
	beat := func() map[string]any {
		t.Helper()
		reply, err := r.heartbeat(c, map[string]any{"sessions": []runner.BeatSession{report}})
		if err != nil {
			t.Fatal(err)
		}
		return reply.(map[string]any)
	}
	again, _ := beat()["work_again"].([]string)
	terminal.Release()
	if len(again) != 1 || again[0] != "a1" {
		t.Fatalf("busy report retries: %v", again)
	}
	if again := beat()["work_again"]; again != nil {
		t.Fatalf("kept report retries: %v", again)
	}
	row, err := workrefs.CurrentRow(r.DB, 7)
	if err != nil || row.ReportedSHA != sha {
		t.Fatalf("kept report: %+v %v", row, err)
	}
}

func TestHeartbeatStopsAReusedHandleWithADifferentSession(t *testing.T) {
	r := registry(t)
	c := workReportConn(r)
	storetest.Exec(t, r.DB, "UPDATE node_sessions SET session = 'old' WHERE agent = 'bob'")
	beat := func(session string) []string {
		t.Helper()
		reply, err := r.heartbeat(c, map[string]any{"sessions": []any{map[string]any{"agent": "bob", "handle": "%1", "session": session}}})
		if err != nil {
			t.Fatal(err)
		}
		return reply.(map[string]any)["stop"].([]string)
	}
	if got := beat("new"); len(got) != 1 || got[0] != "bob" {
		t.Fatalf("different id: %v", got)
	}
	if got := beat(""); len(got) != 0 {
		t.Fatalf("legacy id: %v", got)
	}
	r.mu.Lock()
	r.opening["n1"] = map[string]openClaim{"bob": {}}
	r.mu.Unlock()
	if got := beat("new"); len(got) != 0 {
		t.Fatalf("opening: %v", got)
	}
}
