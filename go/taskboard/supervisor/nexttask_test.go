package supervisor

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
)

func TestAnotherHoldersDeliveryIsNotClaimedAsYours(t *testing.T) {
	waiting := &db.WaitingTask{Task: &db.Task{ID: 1, Title: "work"}, Req: &db.Request{Target: "other", DeliveredAt: sql.NullInt64{Int64: 1, Valid: true}}}
	if line := alreadyDelivered("agent", waiting); line != "" {
		t.Fatalf("another holder's delivery produced %q", line)
	}
}

func TestNextTaskUsesItsCurrentHoldersDelivery(t *testing.T) {
	r, first, next := deliveredNextRig(t)
	requests, err := db.TaskRequests(r.DB, next)
	r.must(err)
	if len(requests) != 1 {
		t.Fatalf("requests: %v", requests)
	}
	_, err = r.DB.Exec("UPDATE board_requests SET target = ? WHERE id = ?", r.k("bob"), requests[0].ID)
	r.must(err)
	rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("carol"), Target: r.k("alice"), Body: "next work", Kind: "task"})
	r.must(err)
	r.must(db.LinkRequest(r.DB, next, rid))
	_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid)
	r.must(err)
	response := r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first))
	if !strings.Contains(fmt.Sprint(response["result"]), fmt.Sprintf("T%d (next work) is yours now", next)) {
		t.Fatalf("finish did not name the holder's delivery: %v", response)
	}
}

func TestFinishSkipsARefusedTaskBeforeChoosingDeliveredWork(t *testing.T) {
	r := newRig(t)
	r.register("eng", "eng/bob", "ops/carol")
	r.agentUp("eng/bob")
	first := r.beginCurrent("eng/bob", "eng", "first work")
	r.must(sessiontest.Set(r.DB, r.k("eng/bob"), states.Running, 0, ""))
	bad := r.newTask("eng/bob", "ops/carol", "unroutable")
	next := r.newTask("eng/bob", "eng", "next work")
	rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("eng"), Target: r.k("eng/bob"), Body: "next work", Kind: "task"})
	r.must(err)
	r.must(db.LinkRequest(r.DB, next, rid))
	_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid)
	r.must(err)
	params := fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first)
	response := r.turnCall("eng/bob", "task.done", params)
	want := fmt.Sprintf("T%d (next work) is yours now", next)
	if !strings.Contains(fmt.Sprint(response["result"]), want) {
		t.Fatalf("finish after T%d was refused: %v", bad, response)
	}
	_, err = r.DB.Exec("DELETE FROM rpc_replies WHERE request_id = 'finish'")
	r.must(err)
	replayed := r.turnCall("eng/bob", "task.done", params)
	if !strings.Contains(fmt.Sprint(replayed["result"]), want) {
		t.Fatalf("effect replay lost the selected task: %v", replayed)
	}
}

func deliveredNextRig(t *testing.T) (*rig, int64, int64) {
	t.Helper()
	r := newRig(t)
	r.bigTeam()
	r.agentUp("alice")
	first := r.beginCurrent("alice", "carol", "first work")
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
	next := r.newTask("alice", "carol", "next work")
	rid, err := db.AddRequest(r.DB, db.NewRequest{Requester: r.k("carol"), Target: r.k("alice"), Body: "next work", Kind: "task"})
	r.must(err)
	r.must(db.LinkRequest(r.DB, next, rid))
	_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = 1 WHERE id = ?", rid)
	r.must(err)
	return r, first, next
}

func TestFinishingNamesTheAlreadyDeliveredNextTask(t *testing.T) {
	for _, action := range []string{"done", "handoff", "owner turn", "ready"} {
		t.Run(action, func(t *testing.T) {
			r, first, next := deliveredNextRig(t)
			method := "task.handoff"
			params := fmt.Sprintf(`{"task":%d,"to":%q,"note":"done","request_id":"finish"}`, first, r.k("bob"))
			switch action {
			case "done":
				method = "task.done"
				params = fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first)
			case "owner turn":
				params = fmt.Sprintf(`{"task":%d,"to":"human","note":"decide","request_id":"finish"}`, first)
			case "ready":
				workspace, _, err := team.WorkspaceID(r.DB, "alice")
				r.must(err)
				r.must(team.SetRule(r.DB, workspace, team.RuleLandBy, r.k("bob"), "p1", 1))
				_, err = db.AddEvent(r.DB, r.k("carol"), "task_new", db.KV{K: "task_id", V: first}, db.KV{K: "draft", V: true})
				r.must(err)
			}
			response := r.turnCall("alice", method, params)
			if action == "ready" && !strings.Contains(fmt.Sprint(response["result"]), "Ready") {
				t.Fatalf("finish did not go to Ready: %v", response)
			}
			said := fmt.Sprint(response["result"])
			if !strings.Contains(said, fmt.Sprintf("T%d (next work) is yours now and was already given to you: start it", next)) || strings.Contains(said, "end the turn here") {
				current, held, _ := db.CurrentTask(r.DB, r.k("alice"))
				t.Fatalf("finish reply: %s; current %d held %t", said, current, held)
			}
			_, err := r.DB.Exec("DELETE FROM rpc_replies WHERE request_id = 'finish'")
			r.must(err)
			replayed := r.turnCall("alice", method, params)
			if !strings.Contains(fmt.Sprint(replayed["result"]), fmt.Sprintf("T%d (next work) is yours now", next)) {
				t.Fatalf("effect replay lost the next task: %v", replayed)
			}
		})
	}
}

func TestAnotherAgentFinishingTellsTheIdleHolderOnce(t *testing.T) {
	r, first, next := deliveredNextRig(t)
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.term.typed = nil
	r.done(first, "done")
	const finished = true
	r.Done(first, r.k("carol"), r.k("alice"), nil, finished)
	r.Done(first, r.k("carol"), r.k("alice"), nil, finished)
	got := strings.Join(r.term.typed, "\n")
	want := fmt.Sprintf("T%d (next work) is yours now", next)
	if strings.Count(got, want) != 1 {
		t.Fatalf("typed %q, want %q once", got, want)
	}
}

func TestLandedNextTaskGetsOnlyOneInstruction(t *testing.T) {
	r, first, next := deliveredNextRig(t)
	requests, err := db.TaskRequests(r.DB, next)
	r.must(err)
	r.must(db.MarkLanded(r.DB, requests[0].ID))
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.term.typed = nil
	r.done(first, "done")
	const finished = true
	r.Done(first, r.k("carol"), r.k("alice"), nil, finished)
	r.Push(r.DB, r.k("alice"), 0)
	got := strings.Join(r.term.typed, "\n")
	if strings.Count(got, fmt.Sprintf("T%d (next work) is yours now", next)) != 1 || strings.Contains(got, "is your task now, the one before it ended") {
		t.Fatalf("typed duplicate instructions: %q", got)
	}
}

func TestReleasedBlockerTellsIdleHolderOfDeliveredWork(t *testing.T) {
	r, first, next := deliveredNextRig(t)
	blocker := r.newTask("bob", "carol", "blocker")
	r.must(db.AddBlock(r.DB, next, blocker))
	r.done(first, "done")
	r.done(blocker, "done")
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.term.typed = nil
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k("alice"))
	r.must(err)
	_, _, err = r.AdvanceCurrentTask(r.DB, r.k("alice"))
	r.must(err)
	got := strings.Join(r.term.typed, "\n")
	if strings.Count(got, fmt.Sprintf("T%d (next work) is yours now", next)) != 1 {
		t.Fatalf("typed %q", got)
	}
}

func TestFinishKeepsLetGoWhenNextTaskCannotStart(t *testing.T) {
	for _, reason := range []string{"none", "blocked", "owner turn"} {
		t.Run(reason, func(t *testing.T) {
			r, first, next := deliveredNextRig(t)
			switch reason {
			case "none":
				r.done(next, "already done")
			case "blocked":
				blocker := r.newTask("bob", "carol", "blocker")
				r.must(db.AddBlock(r.DB, next, blocker))
			case "owner turn":
				r.must(db.PushTurn(r.DB, next, db.Turn{Agent: "p1", By: r.k("alice"), Since: r.clock}))
			}
			response := r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first))
			said := fmt.Sprint(response["result"])
			if !strings.Contains(said, "end the turn here") {
				t.Fatalf("finish reply: %s", said)
			}
		})
	}
}

func TestFinishDeliversAPreviouslyUnsentNextTaskAfterCommit(t *testing.T) {
	r := newRig(t)
	r.bigTeam()
	r.agentUp("alice")
	first := r.beginCurrent("alice", "carol", "first work")
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Running, 0, ""))
	next := r.newTask("alice", "carol", "unsent work")
	response := r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first))
	if !strings.Contains(fmt.Sprint(response["result"]), "end the turn here") {
		t.Fatalf("finish reply: %v", response)
	}
	current, held, err := db.CurrentTask(r.DB, r.k("alice"))
	r.must(err)
	requests, err := db.TaskRequests(r.DB, next)
	r.must(err)
	if !held || current != next || len(requests) != 1 || requests[0].Target != r.k("alice") {
		t.Fatalf("current %d held %t, requests %v", current, held, requests)
	}
}

func TestFinishPushesAnExistingUndeliveredRequest(t *testing.T) {
	r, first, next := deliveredNextRig(t)
	requests, err := db.TaskRequests(r.DB, next)
	r.must(err)
	_, err = r.DB.Exec("UPDATE board_requests SET delivered_at = NULL WHERE id = ?", requests[0].ID)
	r.must(err)
	r.must(sessiontest.Set(r.DB, r.k("alice"), states.Idle, 0, ""))
	r.must(db.SetCursor(r.DB, "batch:"+r.k("alice"), 0))
	r.must(db.SetCursor(r.DB, "notify:"+r.k("alice"), 0))
	r.turnCall("alice", "task.done", fmt.Sprintf(`{"task":%d,"evidence":"done","request_id":"finish"}`, first))
	request, err := db.GetRequest(r.DB, requests[0].ID)
	r.must(err)
	if !request.DeliveredAt.Valid {
		t.Fatalf("existing request was not pushed: %+v", request)
	}
}
