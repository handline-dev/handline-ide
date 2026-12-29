package nodes

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// The commits of open tasks go only to a shared machine, over a direct link that is not counted: the relay and phone data wait.
func TestWorkMirrorIsRefusedOverTheRelayAndPhoneDataAndListsOverADirectLink(t *testing.T) {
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
		t.Fatalf("on phone data: %v", err)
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
