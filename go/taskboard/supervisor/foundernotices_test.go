package supervisor

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

func (r *rig) toFounder() int {
	r.t.Helper()
	var n int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND requester = ?", actor.OwnerKey, db.NoticeRequester).Scan(&n))
	return n
}

// A message of the founder's never seen to arrive is a warning kept under its request, in no line of their inbox.
func TestAFoundersLostMessageIsKeptAsAWarningAndSaysNothing(t *testing.T) {
	for _, written := range []bool{false, true} {
		r, in := peerRigHeld(t, peerinbox.Result{Kind: peerinbox.Delivered})
		rid := r.ask(actor.OwnerKey, r.k((r.k("bob"))), "psst", "say")
		op := requestOp(rid)
		if state, _ := r.sendOnce(r.DB, r.k((r.k("bob"))), op, "psst", "now"); state != Written {
			t.Fatal(state)
		}
		eventually(t, func() bool { return in.enteredCount() == 1 })
		r.must(r.SessionNotDelivered(r.k(("bob")), op, "no inbox", written))
		raw, ok, err := db.Meta(r.DB, fmt.Sprintf("%s%d", db.LostMessagePrefix, rid))
		r.must(err)
		if !written {
			if ok {
				t.Fatalf("unwritten message warned: %q", raw)
			}
			continue
		}
		var u db.Undelivered
		if !ok || json.Unmarshal([]byte(raw), &u) != nil || u.Agent != r.k((r.k("bob"))) || u.At == 0 ||
			strings.HasPrefix(u.Why, "was not written") == written {
			t.Fatalf("written=%v: %q", written, raw)
		}
		if n := r.toFounder(); n != 0 {
			t.Fatalf("written=%v: %d lines to the founder", written, n)
		}
	}
}

// Two of the founder's messages lost in one delivery each warn.
func TestEachOfTheFoundersMessagesLostInOneOpWarns(t *testing.T) {
	r := newRig(t)
	one, two := r.ask(actor.OwnerKey, r.k((r.k("bob"))), "one", "say"), r.ask(actor.OwnerKey, r.k((r.k("bob"))), "two", "say")
	r.deliveryUnknown(r.DB, r.k((r.k("bob"))), requestOp(one, two), "was not read", "send it again")
	for _, rid := range []int64{one, two} {
		if _, ok, _ := db.Meta(r.DB, fmt.Sprintf("%s%d", db.LostMessagePrefix, rid)); !ok {
			t.Fatalf("no warning for %d", rid)
		}
	}
}

// A refused delivery of a task the founder opened is a warning under the task; the board says nothing to the founder.
func TestARefusalOfTheFoundersTaskIsKeptAsAWarningAndSaysNothing(t *testing.T) {
	r := newRig(t)
	tid := r.newUnroutableTask()
	r.DB.Exec("UPDATE tasks SET opened_by = ? WHERE id = ?", actor.OwnerKey, tid)
	if _, _, err := r.AdvanceCurrentTask(r.DB, r.k("eng/bob")); err != nil {
		t.Fatal(err)
	}
	raw, ok, err := db.Meta(r.DB, fmt.Sprintf("%s%d", db.RefusedTaskPrefix, tid))
	r.must(err)
	var u db.Undelivered
	if !ok || json.Unmarshal([]byte(raw), &u) != nil || u.Agent != r.k("eng/bob") || u.Why == "" {
		t.Fatalf("%q", raw)
	}
	if n := r.toFounder(); n != 0 {
		t.Fatalf("%d lines to the founder", n)
	}
}

// A refused delivery of a task its own owner opened goes to the workspace's contact as a say on the task, never to the founder.
func TestARefusalOfASelfOpenedTaskIsToldToTheContact(t *testing.T) {
	r := newRig(t)
	tid := r.newUnroutableTask()
	_, err := r.DB.Exec("UPDATE tasks SET opened_by = ? WHERE id = ?", r.k("eng/bob"), tid)
	r.must(err)
	_, _, err = r.AdvanceCurrentTask(r.DB, r.k("eng/bob"))
	r.must(err)
	var linked int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM task_requests l JOIN requests q ON q.id = l.request_id WHERE l.task_id = ? AND q.target = ? "+
		"AND q.body LIKE ?", tid, r.k("eng"), fmt.Sprintf("T%d could not be delivered%%", tid)).Scan(&linked))
	if _, kept, _ := db.Meta(r.DB, fmt.Sprintf("%s%d", db.RefusedTaskPrefix, tid)); linked != 1 || kept {
		t.Fatalf("the contact is told %d, the founder's warning kept %v", linked, kept)
	}
}

// When the last blocker of the founder's task is done, and its child failed, the board tells them neither; the task still comes free.
func TestADoneTellsAFounderHoldingTheNextTaskNothing(t *testing.T) {
	r := newRig(t)
	waiting := r.newTask(actor.OwnerKey, r.k((r.k("alice"))), "the founder's")
	child := r.newTask(r.k(("alice")), r.k((r.k("alice"))), "child")
	r.must(db.AddBlock(r.DB, waiting, child))
	_, err := r.DB.Exec("UPDATE tasks SET parent_task = ?, done_evidence = 'FAILED: it does not build', done_at = 1 WHERE id = ?", waiting, child)
	r.must(err)
	notices, freed := r.freeBlockedBy(r.DB, child, r.k((r.k("alice"))))
	if len(notices) != 0 || len(freed) != 1 || freed[0] != actor.OwnerKey {
		t.Fatalf("%v %v", notices, freed)
	}
	if n := r.toFounder(); n != 0 {
		t.Fatalf("%d lines to the founder", n)
	}
}

// The founder gets no say when the task's blockers are discarded; the blockers stay until a decision.
func TestTheBoardWritesNothingToTheFounder(t *testing.T) {
	r := newRig(t)
	if rid, err := r.Notice(r.DB, actor.OwnerKey, "a notice", "test"); err != nil || rid != 0 {
		t.Fatal(rid, err)
	}
	if rid := r.typeSay(r.DB, actor.OwnerKey, "a say", db.News("test")); rid != 0 {
		t.Fatal(rid)
	}
	blocker := r.newTask(r.k(("alice")), r.k((r.k("alice"))), "blocker")
	child := r.newTask(r.k(("alice")), r.k((r.k("alice"))), "child")
	waiting := r.newTask(actor.OwnerKey, r.k((r.k("alice"))), "the founder's")
	r.must(db.AddBlock(r.DB, waiting, blocker))
	r.must(db.AddBlock(r.DB, waiting, child))
	_, err := r.DB.Exec("UPDATE tasks SET parent_task = ? WHERE id = ?", waiting, child)
	r.must(err)
	err = r.discard(child, r.k((r.k("alice"))))
	r.must(err)
	err = r.discard(blocker, r.k((r.k("alice"))))
	r.must(err)
	if _, err := r.ReleaseEndedBlockers(); err != nil {
		t.Fatal(err)
	}
	if n := r.toFounder(); n != 0 {
		t.Fatalf("%d lines to the founder", n)
	}
	if left, _ := db.TaskBlockers(r.DB, waiting); len(left) != 2 {
		t.Fatalf("blockers: %v", left)
	}
}
