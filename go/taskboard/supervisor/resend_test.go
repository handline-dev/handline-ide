package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/hold"
)

// after is the holds sweep secs later.
func (r *rig) after(secs int64) {
	r.t.Helper()
	r.clock += secs
	r.must(r.SweepHolds(r.clock))
}

// answered has bob sent the task and answer its message without finishing it, free since.
func (r *rig) answered(tid int64) {
	r.t.Helper()
	_, err := r.exec("UPDATE board_requests SET state = 'done', queue_order = NULL WHERE id IN (SELECT request_id FROM task_requests WHERE task_id = ?)", tid)
	r.must(err)
	r.must(db.RefreshSent(r.DB, tid))
	r.bobIs(states.Idle)
}

func (r *rig) toldStopped() (n int) {
	r.t.Helper()
	r.must(r.row("SELECT COUNT(*) FROM board_requests WHERE body LIKE '%has stopped asking%'").Scan(&n))
	return n
}

func TestAStandingTaskIsSentAgainThreeTimesThenItsOpenerIsToldOnce(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.newTask("bob", "alice", "first")
	r.hasTask(tid)
	r.answered(tid)

	r.after(0)
	r.after(StandingS - 1)
	if n := r.deliveries(tid); n != 1 {
		t.Fatalf("sent again before its time: %d deliveries", n)
	}
	r.after(1)
	if n := r.deliveries(tid); n != 2 || r.bobsCurrent() != tid {
		t.Fatalf("%d deliveries, current T%d", n, r.bobsCurrent())
	}
	for range 8 {
		r.answered(tid)
		r.after(0)
		r.after(3 * StandingS)
	}
	if n, told := r.deliveries(tid), r.toldStopped(); n != 4 || told != 1 {
		t.Fatalf("%d deliveries, told %d times", n, told)
	}
}

func TestATaskReleasedBeforeReleasesMadeItDueIsSentAgain(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask("bob", "alice", "first")
	r.hasTask(tid)
	r.release(tid)
	_, err := r.exec("UPDATE events SET payload = json_remove(payload, '$.after_request') WHERE kind = 'release_task'")
	r.must(err)
	r.bobIs(states.Idle)
	r.after(0)
	r.after(StandingS)
	if n := r.deliveries(tid); n != 2 || r.bobsCurrent() != tid {
		t.Fatalf("%d deliveries, current T%d", n, r.bobsCurrent())
	}
}

func TestATaskQueuedForAFreeAgentAndNeverTypedIsSent(t *testing.T) {
	r := newRig(t)
	// bob has no session yet, so nothing can be typed.
	tid := r.newTask("bob", "alice", "first")
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")) // asks for it, and nothing pushes
	r.must(err)
	const unsent = false
	r.must(db.SetCurrentTask(r.DB, r.k("bob"), 0, unsent))
	r.agentUp(r.k("bob"))
	// Its message is marked told and nothing was typed: the daemon's own fault, whatever caused it.
	var head int64
	r.must(r.row("SELECT request_id FROM task_requests WHERE task_id = ?", tid).Scan(&head))
	r.must(db.SetCursor(r.DB, "notify:"+r.k("bob"), head))
	r.must(db.SetNotifiedSession(r.DB, r.k("bob"), r.liveSession(r.DB, r.k("bob"))))
	r.bobIs(states.Idle)
	typed := len(r.term.typed)
	r.after(StandingS) // the note of the held message is old by now, and the wait starts
	r.after(StandingS)
	if len(r.term.typed) == typed {
		t.Fatal("nothing was typed")
	}
}

func TestAStandingTaskIsNotSentToAnAgentThatCannotTakeItOrHasOtherWork(t *testing.T) {
	for name, set := range map[string]func(r *rig, tid int64){
		"mid-turn":    func(r *rig, _ int64) { r.bobIs(states.Running) },
		"stalled":     func(r *rig, _ int64) { r.bobIs(states.Stalled) },
		"usage limit": func(r *rig, _ int64) { r.life.wait = "wall" },
		"CPU limit": func(r *rig, _ int64) {
			r.LoadHeld = func(string) hold.List { return busyList("the device is at its CPU limit") }
		},
		"another agent has the turn": func(r *rig, tid int64) {
			r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"check it","turn":"alice","request_id":"a1"}`, tid))
		},
		"a person has the turn": func(r *rig, tid int64) {
			r.turnCall(r.k("bob"), "task.comment.add", fmt.Sprintf(`{"task":%d,"text":"now or later? I recommend now","turn":"human","request_id":"p1"}`, tid))
		},
		"other work": func(r *rig, _ int64) { r.newTask("bob", "alice", "next") },
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.agentUp(r.k("bob"))
			tid := r.newTask("bob", "alice", "first")
			r.hasTask(tid)
			r.answered(tid)
			set(r, tid)
			sent := r.deliveries(tid)
			r.after(0)
			r.after(2 * StandingS)
			if n := r.deliveries(tid); n != sent {
				t.Fatalf("%d deliveries", n)
			}
			if raw, _, _ := db.Meta(r.DB, holdKey(tid)); strings.Contains(raw, "free_since") {
				t.Fatalf("counted as standing: %s", raw)
			}
		})
	}
}
