package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
)

// hasTask has bob sent the queued task tid, mid-turn on it.
func (r *rig) hasTask(tid int64) {
	r.t.Helper()
	if changed, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")); err != nil || !changed || r.bobsCurrent() != tid {
		r.t.Fatalf("T%d not sent: %v %v, current T%d", tid, changed, err, r.bobsCurrent())
	}
	r.bobIs(states.Running)
}

func (r *rig) bobsCurrent() int64 {
	r.t.Helper()
	tid, _, err := db.CurrentTask(r.DB, r.k("bob"))
	r.must(err)
	return tid
}

func (r *rig) bobIs(state string) {
	r.t.Helper()
	r.must(sessiontest.Set(r.DB, r.k("bob"), state, 0, ""))
}

func (r *rig) release(tid int64) {
	r.t.Helper()
	r.turnCall(r.k("bob"), "task.release", fmt.Sprintf(`{"task":%d,"reason":"urgent work","request_id":"release%d"}`, tid, tid))
}

func (r *rig) deliveries(tid int64) (n int) {
	r.t.Helper()
	reqs, err := db.TaskRequests(r.DB, tid)
	r.must(err)
	for _, q := range reqs {
		if q.Kind.String == "task" {
			n++
		}
	}
	return n
}

// sweep is a tick late enough that no earlier one throttles it.
func (r *rig) sweep() {
	r.t.Helper()
	r.clock += QueueRetryS
	r.must(r.SweepTaskQueue(r.clock))
}

func TestAReleasedTaskIsSentAgainOnceItsAgentIsFree(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask("bob", "alice", "first")
	r.hasTask(tid)
	r.release(tid)

	r.sweep()
	if n := r.deliveries(tid); n != 1 {
		t.Fatalf("sent in the turn that released it: %d deliveries", n)
	}
	r.must(r.SweepHolds(r.clock))
	if raw, _, _ := db.Meta(r.DB, fmt.Sprintf("taskhold:%d", tid)); !strings.Contains(raw, "mid-turn") {
		t.Fatalf("no reason: %s", raw)
	}

	r.bobIs(states.Idle)
	r.sweep()
	r.sweep()
	if n := r.deliveries(tid); n != 2 || r.bobsCurrent() != tid {
		t.Fatalf("%d deliveries, current T%d", n, r.bobsCurrent())
	}
}

func TestAReleasedTaskDoesNotComeBackInPlaceOfTheOneItWasReleasedFor(t *testing.T) {
	for _, state := range []string{states.Running, states.Idle} {
		t.Run(state, func(t *testing.T) {
			r := newRig(t)
			r.agentUp(r.k("bob"))
			first := r.newTask("bob", "alice", "first")
			r.hasTask(first)
			urgent := r.newTask("bob", "alice", "urgent")
			r.release(first)
			r.bobIs(state)

			r.sweep()
			r.sweep()
			if r.bobsCurrent() != urgent || r.deliveries(first) != 1 {
				t.Fatalf("current T%d, %d deliveries of the released one", r.bobsCurrent(), r.deliveries(first))
			}

			r.done(urgent, "did it")
			r.bobIs(states.Idle)
			r.sweep()
			r.sweep()
			if r.bobsCurrent() != first || r.deliveries(first) != 2 {
				t.Fatalf("current T%d, %d deliveries", r.bobsCurrent(), r.deliveries(first))
			}
		})
	}
}

func TestATaskReleasedToADraftOrAnsweredIsNotSentAgain(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	draft := r.newTask("bob", "alice", "first")
	r.hasTask(draft)
	_, err := r.exec("UPDATE tasks SET queued_by = NULL WHERE id = ?", draft)
	r.must(err)
	r.release(draft)
	r.bobIs(states.Idle)
	r.sweep()
	if n := r.deliveries(draft); n != 1 {
		t.Fatalf("a draft was sent: %d", n)
	}

	answered := r.newTask("bob", "alice", "second")
	r.hasTask(answered)
	_, err = r.exec("UPDATE board_requests SET state = 'done', queue_order = NULL WHERE id IN (SELECT request_id FROM task_requests WHERE task_id = ?)", answered)
	r.must(err)
	r.must(db.RefreshSent(r.DB, answered))
	r.bobIs(states.Idle)
	r.sweep()
	if n := r.deliveries(answered); n != 1 {
		t.Fatalf("an answered task was sent again: %d", n)
	}
	r.must(r.SweepHolds(r.clock))
	raw, _, _ := db.Meta(r.DB, fmt.Sprintf("taskhold:%d", answered))
	if want := "bob was sent it and answered without finishing it: it goes on when bob starts it"; !strings.Contains(r.named(raw), want) {
		t.Fatalf("the board's reason is not the picker's: %s", raw)
	}
}
