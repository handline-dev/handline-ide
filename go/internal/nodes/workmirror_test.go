package nodes

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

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

// A session's report of its commit is kept for the task its agent holds, at that task's claim.
func TestABeatsWorkReportIsKeptForTheHeldTaskOnce(t *testing.T) {
	r := registry(t)
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	sha := strings.Repeat("a", 40)
	session := runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: sha}}
	r.noteWork("n1", session)
	pending, err := workrefs.Pending(r.DB)
	if err != nil || len(pending) != 1 || pending[0].ReportedSHA != sha || pending[0].ReportedNode != "n1" || pending[0].ReportedAgent != "a1" || pending[0].ReportedDir != "/runner/repo" {
		t.Fatalf("pending: %+v %v", pending, err)
	}
	r.noteWork("n1", runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: "not a sha"}})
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
	if _, err := r.DB.Exec("INSERT INTO task_refs(task, claim, ref, sha, folder, closed_at) VALUES(1, 1, ?, ?, ?, 1)", ref, sha, repo); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.DB, "INSERT INTO task_refs(task, claim, ref, sha, folder, closed_at) VALUES(1, 0, 'refs/handline/work/1-0', 'old', 'repo', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO task_refs(task, claim, ref, sha, folder) VALUES(1, 2, 'refs/handline/work/1-2', '', '')")
	storetest.Exec(t, r.DB, "UPDATE tasks SET claim = 2 WHERE id = 1")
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
	storetest.Exec(t, r.DB, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'work', 'a1', 'p1', 1)")
	storetest.Exec(t, r.DB, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'IDLE', 1, 7)")
	first := strings.Repeat("a", 40)
	r.noteWork("n1", runner.BeatSession{Agent: "a1", Handle: "h1", Work: &runner.BeatWork{Repo: "/runner/repo", SHA: first}})
	storetest.Exec(t, r.DB, "UPDATE agent_state SET current_task = NULL WHERE agent = 'a1'") // taken back: it holds nothing now
	rescued := strings.Repeat("b", 40)
	listed := []runner.BeatRescue{{Agent: "a1", Repo: "/runner/repo", SHA: rescued}, {Agent: "a1", Repo: "/runner/repo", SHA: "not a sha"}}
	if held := r.noteRescues("n1", listed); len(held) != 0 {
		t.Fatalf("held before it was copied: %v", held)
	}
	got := r.Rescues()
	if len(got) != 1 || got[0].Task != 7 || got[0].SHA != rescued || got[0].Node != "n1" || got[0].Repo != "/runner/repo" {
		t.Fatalf("the rescues to copy: %+v", got)
	}
	if err := workrefs.NoteRescued(r.DB, got[0].Task, got[0].Claim, rescued, "/main/repo", 1); err != nil {
		t.Fatal(err)
	}
	if held := r.noteRescues("n1", listed); len(held) != 1 || held[0] != rescued || len(r.Rescues()) != 0 {
		t.Fatalf("after the copy: held %v, still to copy %+v", held, r.Rescues())
	}
	if held := r.noteRescues("n1", nil); len(held) != 0 || len(r.Rescues()) != 0 {
		t.Fatalf("a machine that lists none: %v", held)
	}
}
