package supervisor

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// newTask opens an approved task with no request out: queued, never delivered.
func (r *rig) newTask(owner, opener, title string) int64 {
	r.t.Helper()
	tid, err := db.NewTask(r.DB, title, r.k(owner), r.k(opener), 0, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.DB, tid, r.k(opener))
	r.must(err)
	return tid
}

func TestAdvanceDeliversTheNextQueuedTaskAndMakesItCurrent(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("alice")), "write the doc")
	changed, refused, err := r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	if !changed || len(refused) != 0 {
		t.Fatalf("%v %v", changed, refused)
	}
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("bob"))); !ok || cur != tid {
		t.Fatalf("current %d %v", cur, ok)
	}
	reqs, _ := db.TaskRequests(r.DB, tid)
	if len(reqs) != 1 || reqs[0].Requester != r.k(("alice")) || reqs[0].Target != r.k(("bob")) || reqs[0].Kind.String != "task" || reqs[0].Body != "write the doc" {
		t.Fatalf("%+v", reqs)
	}
	task, _ := db.GetTask(r.DB, tid)
	if !task.SentAt.Valid {
		t.Fatal("sent_at not set")
	}
	// the same task with its request out is still being asked: nothing more to advance
	if changed, _, _ := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); changed {
		t.Fatal("advanced past a task still asking")
	}
	// the founder holds no current task
	if changed, _, _ := r.AdvanceCurrentTask(r.DB, r.k(("human"))); changed {
		t.Fatal("advanced the founder")
	}
}

// newUnroutableTask queues a task for eng/bob that its opener ops/carol, an agent of another workspace, may not ask of it; eng leads its
// workspace.
func (r *rig) newUnroutableTask() int64 {
	r.t.Helper()
	r.register("eng", "eng/bob", "ops/carol")
	return r.newTask("eng/bob", "ops/carol", "unroutable")
}

func TestAdvanceDeliversATaskHandedBackToItsOpenerAsItsOwnWork(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("bob")), "finish the doc")
	changed, refused, err := r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	if !changed || len(refused) != 0 {
		t.Fatalf("%v %v", changed, refused)
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != tid {
		t.Fatal(cur)
	}
	reqs, _ := db.TaskRequests(r.DB, tid)
	if len(reqs) != 1 || reqs[0].Target != r.k(("bob")) || reqs[0].Kind.String != "task" || reqs[0].Body != "finish the doc" {
		t.Fatalf("%+v", reqs)
	}
}

func TestSelfDeliveryCarriesWhatItsRequestsClosedWith(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(r.k("bob"), r.k(("bob")), "finish the doc")
	asked := r.ask(r.k("bob"), r.k(("alice")), "which format?", "ask")
	r.must(db.LinkRequest(r.DB, tid, asked))
	if ok, err := db.CloseIfQueued(r.DB, asked, "done", "pdf"); !ok || err != nil {
		t.Fatal(ok, err)
	}
	task, _ := db.GetTask(r.DB, tid)
	row, _ := db.GetRequest(r.DB, r.selfDelivery(r.DB, r.k(("bob")), task))
	if r.ids(row.Body) != fmt.Sprintf("finish the doc\n\nanswer to #%d: pdf", asked) {
		t.Fatal(row.Body)
	}
}

func TestAdvanceRecordsARefusedDeliveryOnceAndTellsItsOpener(t *testing.T) {
	r := newRig(t)
	tid := r.newUnroutableTask()
	other := r.newTask("eng/bob", "eng", "fine")
	changed, refused, err := r.AdvanceCurrentTask(r.DB, r.k("eng/bob"))
	r.must(err)
	if !changed {
		t.Fatal("the second task was not delivered")
	}
	if refused[tid] == "" {
		t.Fatalf("%v", refused)
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k("eng/bob")); cur != other {
		t.Fatal(cur)
	}
	var n int
	_ = r.row("SELECT COUNT(*) FROM events WHERE kind = 'task_deliver_refused'").Scan(&n)
	r.AdvanceCurrentTask(r.DB, r.k("eng/bob"))
	var m int
	_ = r.row("SELECT COUNT(*) FROM events WHERE kind = 'task_deliver_refused'").Scan(&m)
	if n != 1 || m != 1 {
		t.Fatalf("a permanent refusal fills the log: %d %d", n, m)
	}
	var told int
	_ = r.row("SELECT COUNT(*) FROM requests WHERE requester = ? AND target = 'ops/carol' AND body LIKE ?", db.NoticeRequester, fmt.Sprintf("T%d could not be delivered%%", tid)).Scan(&told)
	if told != 1 {
		t.Fatalf("ops/carol opened it, so it is told once: %d", told)
	}
}

func TestAdvanceClearsACurrentTaskThatHasNothingLeft(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(r.k("bob"), r.k(("alice")), "done soon")
	db.SetCurrentTask(r.DB, r.k(("bob")), tid, true)
	r.done(tid, "ok")
	if changed, _, _ := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); !changed {
		t.Fatal("not cleared")
	}
	if _, ok, _ := db.CurrentTask(r.DB, r.k(("bob"))); ok {
		t.Fatal("still current")
	}
	// a blocked current task is let go
	blocked := r.newTask(r.k("bob"), r.k(("alice")), "blocked")
	db.SetCurrentTask(r.DB, r.k(("bob")), blocked, true)
	blocker := r.newTask(r.k("alice"), r.k(("alice")), "first")
	db.AddBlock(r.DB, blocked, blocker)
	if changed, _, _ := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); !changed {
		t.Fatal("kept a blocked current task")
	}
	if _, ok, _ := db.CurrentTask(r.DB, r.k(("bob"))); ok {
		t.Fatal("still current")
	}
}

func TestQueueDeliverSaysWhetherTheTaskWentOut(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid, _ := db.NewTask(r.DB, "job", r.k(("bob")), r.k(("alice")), 0, db.DefaultPriority, "", 0, "")
	db.SetTaskQueued(r.DB, tid, r.k(("human")))
	row, _ := db.GetTask(r.DB, tid)
	msg, err := r.QueueDeliver(r.DB, tid, r.k(("human")), true, row)
	r.must(err)
	if r.named(msg) != "task T1 is queued (human) - bob was free, so it went out now" {
		t.Fatal(msg)
	}
	// a busy owner: queued behind the one it holds
	busy := r.newTask(r.k("bob"), r.k(("alice")), "second")
	row, _ = db.GetTask(r.DB, busy)
	msg, _ = r.QueueDeliver(r.DB, busy, r.k(("human")), true, row)
	if r.named(msg) != "task T2 is queued (human)" {
		t.Fatal(msg)
	}
	// back to draft
	if msg, _ := r.QueueDeliver(r.DB, busy, r.k(("human")), false, row); r.named(msg) != "task T2 is draft (human)" {
		t.Fatal(msg)
	}
	// the founder's task: the card goes back on their board
	ft, _ := db.NewTask(r.DB, "decide", r.k(("human")), r.k(("alice")), 0, db.DefaultPriority, "decision", 0, "")
	row, _ = db.GetTask(r.DB, ft)
	msg, _ = r.QueueDeliver(r.DB, ft, r.k(("human")), true, row)
	if r.named(msg) != "task T3 is queued (human) - its card is on human's board" {
		t.Fatal(msg)
	}
}

func TestADiscardedBlockerHoldsWhatItBlockedOnce(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	blocker := r.newTask(r.k("alice"), r.k(("alice")), "first")
	waiting := r.newTask(r.k("bob"), r.k(("alice")), "second")
	db.AddBlock(r.DB, waiting, blocker)
	r.must(r.discard(blocker, r.k(("alice"))))
	freed, err := r.ReleaseEndedBlockers()
	r.must(err)
	if len(freed) != 0 {
		t.Fatalf("%v", freed)
	}
	if bs, _ := db.TaskBlockers(r.DB, waiting); len(bs) != 1 {
		t.Fatalf("blockers %v", bs)
	}
	turns, err := db.Turns(r.DB, waiting)
	if err != nil || len(turns) != 1 || turns[0].Agent != r.k("alice") {
		t.Fatalf("turns %+v, %v", turns, err)
	}
	again, _ := r.ReleaseEndedBlockers()
	if len(again) != 0 {
		t.Fatalf("released: %v", again)
	}
	turns, err = db.Turns(r.DB, waiting)
	if err != nil || len(turns) != 1 {
		t.Fatalf("turn duplicated: %+v, %v", turns, err)
	}
}

func TestReporterUnblocksAndTheAssigneeGetsTheTaskBack(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	dependent := r.newTask(r.k("bob"), r.k("alice"), "dependent")
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")); return err }())
	blocker := r.newTask(r.k("carol"), r.k("carol"), "blocker")
	r.must(db.AddBlock(r.DB, dependent, blocker))
	r.must(r.discard(blocker, r.k("carol")))
	_, err := r.ReleaseEndedBlockers()
	r.must(err)
	turns, err := db.Turns(r.DB, dependent)
	if err != nil || len(turns) != 1 || turns[0].Agent != r.k("alice") {
		t.Fatalf("turns = %+v, %v", turns, err)
	}
	r.turnCall(r.k("alice"), "task.edit", fmt.Sprintf(`{"task":%d,"unblock":%d,"request_id":"unblock"}`, dependent, blocker))
	current, held, err := db.CurrentTask(r.DB, r.k("bob"))
	if err != nil || !held || current != dependent {
		t.Fatalf("assignee current = %d, %v, %v", current, held, err)
	}
}

func TestADoneBlockerReleasesOncePerFinishAndAChildsResultIsNotTold(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	parent := r.newTask(r.k("bob"), r.k(("alice")), "parent")
	child, _ := db.NewTask(r.DB, "child", r.k(("alice")), r.k(("bob")), parent, db.DefaultPriority, "", 0, "")
	db.AddBlock(r.DB, parent, child)
	r.done(child, "built it")
	freed, err := r.ReleaseEndedBlockers()
	r.must(err)
	if len(freed) != 1 || freed[0] != parent {
		t.Fatalf("%v", freed)
	}
	var results int
	_ = r.row("SELECT COUNT(*) FROM events WHERE kind = 'child_result_told'").Scan(&results)
	if results != 0 || strings.Contains(strings.Join(r.term.typed, "\n"), "done by alice") {
		t.Fatalf("a child's result that did not fail is not told to the parent's owner: %d %q", results, r.term.typed)
	}
	typed := strings.Join(r.term.typed, "\n")
	if left, _ := db.PendingNotices(r.DB, r.k(("bob"))); len(left) != 0 {
		t.Fatalf("a shown notice stays pending: %+v", left)
	}
	if strings.Contains(r.named(typed), "is unblocked") {
		t.Fatalf("the task went out, the unblocked say is extra: %q", r.term.typed)
	}
	// the block row stays for a reopen: no second release for the same finish
	r.ReleaseEndedBlockers()
	var released int
	_ = r.row("SELECT COUNT(*) FROM events WHERE kind = 'released_at_done'").Scan(&released)
	if released != 1 {
		t.Fatalf("released again for the same finish: %d", released)
	}
}

// A task its owner was told and holds, blocked while it works on it, goes out to it no more when the blocker ends: the unblock notice is
// what tells it, never withdrawn as if the task had gone out again.
func TestTheReporterOfAHeldTaskIsToldOfTheDiscard(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	held := r.newTask(r.k("bob"), r.k("alice"), "held")
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); return err }())
	if cur, _, _ := db.CurrentTask(r.DB, r.k("bob")); cur != held {
		t.Fatalf("current %d", cur)
	}
	blocker := r.newTask(r.k("alice"), r.k("alice"), "blocker")
	db.AddBlock(r.DB, held, blocker)
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); return err }()) // blocked: it holds nothing current
	if cur, ok, _ := db.CurrentTask(r.DB, r.k("bob")); ok && cur == held {
		t.Fatal("a blocked task stayed current")
	}
	r.must(r.discard(blocker, r.k(("carol"))))
	r.term.typed = nil
	if _, err := r.ReleaseEndedBlockers(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(r.term.typed, "\n"), "T1 waits on T2") {
		t.Fatalf("%q", r.term.typed)
	}
	var withdrawn int
	_ = r.row("SELECT COUNT(*) FROM requests WHERE state = 'withdrawn'").Scan(&withdrawn)
	if withdrawn != 0 {
		t.Fatalf("the notice was withdrawn: %d", withdrawn)
	}
}

func TestAReporterIsToldWhileTheAssigneeIsBusy(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	busy := r.newTask(r.k("bob"), r.k(("alice")), "first")
	r.must(func() error { _, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); return err }())
	blocker := r.newTask(r.k("alice"), r.k(("alice")), "blocker")
	waiting := r.newTask(r.k("bob"), r.k(("alice")), "second")
	db.AddBlock(r.DB, waiting, blocker)
	r.must(r.discard(blocker, r.k(("carol")))) // not the blocker's owner, so the event's agent is the closer
	r.term.typed = nil
	if _, err := r.ReleaseEndedBlockers(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(r.term.typed, "\n"), "T3 waits on T2") {
		t.Fatalf("%q", r.term.typed)
	}
	// The hold is recorded once for the dependent and the discarded blocker.
	var events int
	r.row("SELECT COUNT(*) FROM events WHERE kind = 'held_at_discard' AND agent = 'carol' AND json_extract(payload, '$.task_id') = ? AND json_extract(payload, '$.blocks_on') = ?",
		waiting, blocker).Scan(&events)
	if events != 1 {
		t.Fatalf("held_at_discard event: %d", events)
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != busy {
		t.Fatalf("current %d", cur)
	}
}

func TestTheDiscardHoldTellsTheReporterAndADraftHearsNothing(t *testing.T) {
	for _, c := range []struct {
		name  string
		draft bool
		setup func(r *rig) int64
	}{
		{"a draft goes nowhere", true, func(r *rig) int64 { return 0 }},
		{"a higher task goes first", false, func(r *rig) int64 {
			tid, _ := db.NewTask(r.DB, "urgent", r.k(("bob")), r.k(("alice")), 0, 1, "", 0, "")
			db.SetTaskQueued(r.DB, tid, r.k(("alice")))
			return tid
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			r.agentUp(r.k("bob"))
			r.agentUp(r.k("alice"))
			blocker := r.newTask(r.k("alice"), r.k(("alice")), "blocker")
			waiting, _ := db.NewTask(r.DB, "second", r.k(("bob")), r.k(("alice")), 0, db.DefaultPriority, "", 0, "")
			if !c.draft {
				db.SetTaskQueued(r.DB, waiting, r.k(("alice")))
			}
			db.AddBlock(r.DB, waiting, blocker)
			c.setup(r)
			r.must(r.discard(blocker, r.k(("carol"))))
			if _, err := r.ReleaseEndedBlockers(); err != nil {
				t.Fatal(err)
			}
			told := strings.Contains(strings.Join(r.term.typed, "\n"), fmt.Sprintf("T%d waits on T%d", waiting, blocker))
			if c.draft && told {
				t.Fatalf("a draft's owner was told it is unblocked: %q", r.term.typed)
			}
			if !c.draft && !told {
				t.Fatalf("a queued task's owner was not told it is unblocked: %q", r.term.typed)
			}
			if st, _ := db.TaskState(r.DB, must(db.GetTask(r.DB, waiting))); c.draft && st != "draft" {
				t.Fatalf("a draft whose blocker closed is %s", st)
			}
			var refusals int
			r.must(r.row("SELECT COUNT(*) FROM events WHERE kind = 'task_deliver_refused'").Scan(&refusals))
			if refusals != 0 {
				t.Fatal("the unblock notice made the draft look sent, and its delivery on nobody's behalf was refused")
			}
		})
	}
}

// The stall this guards against: a comment with no @ on a task never reached the agent holding it, and it sat idle.
func TestACommentWithNoAtTellsTheAssigneeWhateverTheTaskState(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("alice")), "job")
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "check the cache", "", later))
	if says := r.saysTo(r.k("bob")); len(says) != 1 || !strings.Contains(says[0], "T1 comment by alice/lead: check the cache") {
		t.Fatalf("the assignee of a task not yet doing was not told of a comment with no @: %q", says)
	}
	r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "check it twice", "", later))
	if says := r.saysTo(r.k("bob")); len(says) != 2 {
		t.Fatalf("a comment with no @ did not reach the doing assignee: %q", says)
	}
	if says := r.saysTo(r.k("alice")); len(says) != 0 {
		t.Fatalf("the writer was told: %q", says)
	}
}

// The stall this guards against: the founder commented on a task it holds and nobody was told. Its reporter is; the founder, who reads the
// board, gets no inbox row.
func TestTheFoundersCommentOnATaskItHoldsReachesTheReporter(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(actor.OwnerKey, r.k(("alice")), "decide")
	r.must(r.tellComment(r.DB, tid, actor.OwnerKey, "added", "go with the reassign model", "", later))
	if says := r.saysTo(r.k("alice")); len(says) != 1 || says[0] != "T1 comment by human: go with the reassign model" {
		t.Fatalf("the reporter was not told: %q", says)
	}
	if says := r.saysTo(actor.OwnerKey); len(says) != 0 {
		t.Fatalf("the founder was told: %q", says)
	}
}

func TestSweepTaskQueueDeliversAWaitingTaskToAFreeOwnerAndBacksOffWhenNothingLands(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("alice")), "waiting job")
	r.must(r.SweepTaskQueue(r.clock))
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != tid {
		t.Fatalf("current %d", cur)
	}
	if !r.logged("bob: a queued task was waiting and it is free - delivered") {
		t.Fatal(r.logs)
	}
	// a refusing task sets the retry clock
	r2 := newRig(t)
	r2.newUnroutableTask()
	r2.must(r2.SweepTaskQueue(r2.clock))
	if n, _ := db.Cursor(r2.DB, "taskqueue:"+r2.k("eng/bob")); n != r2.clock {
		t.Fatalf("retry clock %d", n)
	}
	r2.logs = nil
	r2.must(r2.SweepTaskQueue(r2.clock + 10))
	var events int
	r2.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'task_deliver_refused'").Scan(&events)
	if events != 1 {
		t.Fatalf("retried inside the minute: %d", events)
	}
}

// An agent's current task, begun, waits on a task of its own behind it: the wait counts, so the agent moves on through its queue, and the
// waiting task comes back once the blocker is done.
func TestABegunTaskWaitingOnATaskOfItsOwnStepsAsideUntilTheBlockerIsDone(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.newTask(r.k("bob"), r.k(("alice")), "the graph")
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	_, err = db.AddEvent(r.DB, r.k(("bob")), "task_begin", db.KV{K: "task_id", V: held})
	r.must(err)
	other := r.newTask(r.k("bob"), r.k(("alice")), "something else")
	blocker := r.newTask(r.k("bob"), r.k(("alice")), "the frame the graph follows")
	_, err = r.exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", held, blocker)
	r.must(err)
	next := func(want int64, why string) {
		t.Helper()
		if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != want {
			t.Fatalf("current is T%d, want T%d: %s", cur, want, why)
		}
	}
	r.must(r.SweepTaskQueue(r.clock))
	next(other, "the waiting task steps aside for the next in the queue")
	_, err = db.MarkTaskDone(r.DB, other, "done")
	r.must(err)
	_, _, err = r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	next(blocker, "the waiting task is skipped while its blocker is open")
	_, err = db.MarkTaskDone(r.DB, blocker, "framed")
	r.must(err)
	_, _, err = r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	next(held, "back once its blocker is done")
}

// register gives each name an agent row, so the daemon knows it.
func (r *rig) register(names ...string) { teamtest.Seed(r.t, r.home, names...) }

// saysTo is the bodies of the says written to agent's inbox.
func (r *rig) saysTo(agent string) []string {
	r.t.Helper()
	rows, err := r.rows("SELECT body FROM requests WHERE target=? AND kind='say' ORDER BY id", r.k(agent))
	r.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var b string
		r.must(rows.Scan(&b))
		out = append(out, r.named(b))
	}
	r.must(rows.Err())
	return out
}

// The stall this guards against: the holder of a task asked, in a comment on it, an agent with no part in the task to discard a duplicate, and
// nobody was told. Anyone named with @ is told, and only they: not the assignee, the writer or the opener.
func TestACommentReachesTheAgentsItNamesWhateverTheTaskState(t *testing.T) {
	r := newRig(t)
	r.register("carol", "dave")
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("alice")), "job")
	r.must(r.tellComment(r.DB, tid, r.k(("bob")), "added", "@carol please discard T2, it duplicates this; mail x@dave.example and @nobody", "", later)) // local-ref-ok: an address names nobody
	if says := r.saysTo(r.k("carol")); len(says) != 1 || !strings.Contains(says[0], "T1 comment by bob/lead: @carol please discard T2") {
		t.Fatalf("the agent named was not told: %q", says)
	}
	for _, a := range []string{r.k(("alice")), r.k(("dave")), "nobody", actor.OwnerKey} {
		if says := r.saysTo(a); len(says) != 0 {
			t.Fatalf("%s was told: %q", a, says)
		}
	}
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "edited", "@alice @carol mind the cache", "", later))
	if len(r.saysTo(r.k("alice"))) != 0 || len(r.saysTo(r.k("carol"))) != 2 || len(r.saysTo(r.k("bob"))) != 0 {
		t.Fatalf("the writer or the assignee was told, or the agent named was not: %q %q %q", r.saysTo(r.k("alice")), r.saysTo(r.k("carol")), r.saysTo(r.k("bob")))
	}
}

// Told at once: the holder of the task, the reader a say named, a reader the comment names with @ (and then only it), and anyone when the comment
// is sent now. The task's opener, with no @ or say, is not told.
func TestACommentIsToldAtOnceOnlyToWhomItIsAimedAt(t *testing.T) {
	r := newRig(t)
	r.register("carol")
	r.agentUp(r.k("carol"))
	r.agentUp(r.k("bob"))
	r.must(sessiontest.Set(r.DB, r.k(("carol")), states.Idle, 0, ""))
	tid := r.newTask(r.k("bob"), r.k(("carol")), "job")
	r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "plain", "", later))
	if len(r.saysTo(r.k("carol"))) != 0 || len(r.saysTo(r.k("bob"))) != 1 {
		t.Fatalf("a comment with no @ is told to the holder only: carol %q, bob %q", r.saysTo(r.k("carol")), r.saysTo(r.k("bob")))
	}
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "@carol look", "", later))
	if len(r.term.typed) != 1 || len(r.saysTo(r.k("carol"))) != 1 || !strings.Contains(r.term.last(), "T1 comment by alice/lead: @carol look") {
		t.Fatalf("the reader named with @ was not told at once, or not alone: %q", r.term.typed)
	}
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "said", r.k(("bob")), later))
	if len(r.term.typed) != 1 || !strings.Contains(r.term.last(), "T1 comment by alice/lead: said") {
		t.Fatalf("the reader a say named was not told at once: %q", r.term.typed)
	}
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "urgent", "", atOnce))
	if len(r.term.typed) != 2 {
		t.Fatalf("a comment sent now was not told at once to both readers: %q", r.term.typed)
	}
}

// beginCurrent makes a new task of owner's current and begun, as `hl task start` leaves it.
func (r *rig) beginCurrent(owner, opener, title string) int64 {
	r.t.Helper()
	tid := r.newTask(owner, opener, title)
	owner = r.k(owner)
	_, _, err := r.AdvanceCurrentTask(r.DB, owner)
	r.must(err)
	_, err = db.AddEvent(r.DB, owner, "task_begin", db.KV{K: "task_id", V: tid})
	r.must(err)
	return tid
}

// The stall this guards against: a lead's one current task waits on another agent's task, and its queued tasks never reached it.
func TestSweepGivesAnAgentItsNextTaskWhileItsBegunTaskWaits(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.beginCurrent(r.k("bob"), r.k(("alice")), "the review")
	blocker := r.newTask(r.k("carol"), r.k(("bob")), "the list to review")
	_, err := r.exec("INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(?, ?, 1)", held, blocker)
	r.must(err)
	next := r.newTask(r.k("bob"), r.k(("alice")), "the next one")
	r.newTask(r.k("bob"), r.k(("alice")), "the one after")

	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Running, 0, ""))
	r.must(r.SweepTaskQueue(r.clock))
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != next {
		t.Fatalf("current is T%d, want the next queued T%d", cur, next)
	}
	if st, _ := db.TaskState(r.DB, must(db.GetTask(r.DB, held))); st != "queued" {
		t.Fatalf("the blocked task reads %s", st)
	}
	if begun, _ := db.Begun(r.DB, held); !begun {
		t.Fatal("the blocked task lost its begin")
	}
}

// A begun task past its timeout that nobody answered pings its idle holder once per overrun notice when nothing else is queued for it.
func TestSweepPingsTheIdleHolderOfAnOverdueTaskOncePerNotice(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.beginCurrent(r.k("bob"), r.k(("alice")), "the long one")
	r.must(db.AdvanceTaskTimeout(r.DB, tid, r.clock, db.DefaultTaskTimeoutS))
	row, err := db.GetTask(r.DB, tid)
	r.must(err)
	r.must(sessiontest.Set(r.DB, r.k(("bob")), states.Idle, 0, ""))

	r.must(r.SweepTaskQueue(r.clock))
	if says := r.saysTo(r.k("bob")); len(says) != 0 {
		t.Fatalf("a task within its timeout pinged its holder: %q", says)
	}
	// the clock runs past its end, and its holder was told
	_, err = r.exec("UPDATE tasks SET timeout_at = ? WHERE id = ?", row.TimeoutAt.Int64-db.DefaultTaskTimeoutS-60, tid)
	r.must(err)
	_, err = db.AddEvent(r.DB, r.k(("bob")), "task_timeout_exceeded", db.KV{K: "task_id", V: tid}, db.KV{K: "over_s", V: 60})
	r.must(err)
	r.must(r.SweepTaskQueue(r.clock))
	r.must(r.SweepTaskQueue(r.clock + 1))
	if says := r.saysTo(r.k("bob")); len(says) != 1 || !strings.HasPrefix(says[0], fmt.Sprintf("T%d (the long one) is past its timeout, unanswered. Do it", tid)) {
		t.Fatalf("says to bob = %q, want one overdue ping", says)
	}

	next := r.newTask(r.k("bob"), r.k(("alice")), "the next one")
	r.must(r.SweepTaskQueue(r.clock + 2))
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != next {
		t.Fatalf("current is T%d, want T%d once something is queued behind the overdue one", cur, next)
	}
}

// overrun puts task tid past its timeout and records its overrun notice, as the timebox tick does.
func (r *rig) overrun(tid int64) {
	r.t.Helper()
	_, err := r.exec("UPDATE tasks SET timeout_at = ? WHERE id = ?", r.clock-60, tid)
	r.must(err)
	_, err = db.AddEvent(r.DB, r.k("bob"), "task_timeout_exceeded", db.KV{K: "task_id", V: tid}, db.KV{K: "over_s", V: 60})
	r.must(err)
}

// idleSweeps runs n queue sweeps ~35 s apart with bob idle at each.
func (r *rig) idleSweeps(n int64) {
	r.t.Helper()
	for i := int64(0); i < n; i++ {
		r.must(sessiontest.Set(r.DB, r.k("bob"), states.Idle, 0, ""))
		r.must(r.SweepTaskQueue(r.clock + i*35))
	}
}

// The lander got 3,557 notices in 25 h: its two overdue tasks were swapped every tick.
func TestSweepNeverSwapsAnIdleHolderBetweenTwoOverdueTasks(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	cur := r.beginCurrent(r.k("bob"), r.k("alice"), "the long one")
	other := r.newTask(r.k("bob"), r.k("alice"), "the other long one")
	r.overrun(cur)
	r.overrun(other)
	r.must(db.PauseTaskTimeout(r.DB, other, r.clock)) // the timebox pauses a task that is not current
	r.idleSweeps(10)
	if now, _, _ := db.CurrentTask(r.DB, r.k("bob")); now != cur {
		t.Fatalf("current is T%d, want T%d kept: the waiting one is overdue too", now, cur)
	}
	if says := r.saysTo(r.k("bob")); len(says) != 1 || !strings.HasPrefix(says[0], fmt.Sprintf("T%d (the long one) is past its timeout, unanswered. Do it", cur)) {
		t.Fatalf("says to bob = %q, want one overdue ping", says)
	}
}

// An overdue task moves its idle holder to a fresh one once, and then the sweep is quiet.
func TestSweepMovesAnIdleHolderOffAnOverdueTaskOnce(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	cur := r.beginCurrent(r.k("bob"), r.k("alice"), "the long one")
	next := r.newTask(r.k("bob"), r.k("alice"), "the next one")
	r.overrun(cur)
	r.idleSweeps(10)
	if now, _, _ := db.CurrentTask(r.DB, r.k("bob")); now != next {
		t.Fatalf("current is T%d, want the fresh T%d", now, next)
	}
	if says := r.saysTo(r.k("bob")); len(says) != 1 || !strings.HasPrefix(says[0], fmt.Sprintf("T%d is past its timeout, unanswered, so T%d", cur, next)) {
		t.Fatalf("says to bob = %q, want one move", says)
	}
}

func TestABlockedTaskFreesItsOwnerAndComesBackWithoutPreempting(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	held := r.beginCurrent(r.k("bob"), r.k(("alice")), "the review")
	blocker := r.newTask(r.k("carol"), r.k(("bob")), "the list to review")
	next := r.newTask(r.k("bob"), r.k(("alice")), "the next one")
	r.must(db.AddBlock(r.DB, held, blocker))
	r.must(db.SetCurrentTask(r.DB, r.k(("bob")), 0, false)) // as task.edit leaves it
	r.Edited(taskwrites.Edited{Task: held, By: r.k(("bob")), Freed: []string{r.k("bob")}})
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != next {
		t.Fatalf("current is T%d, want T%d at once", cur, next)
	}
	doing := 0
	for _, tid := range []int64{held, blocker, next} {
		if st, _ := db.TaskState(r.DB, must(db.GetTask(r.DB, tid))); st == "doing" && must(db.GetTask(r.DB, tid)).Owner == r.k(("bob")) {
			doing++
		}
	}
	if doing != 1 {
		t.Fatalf("bob has %d doing", doing)
	}
	must(db.RemoveBlock(r.DB, held, blocker))
	if changed, _, _ := r.AdvanceCurrentTask(r.DB, r.k(("bob"))); changed {
		t.Fatal("an unblocked task took bob off the one it is on")
	}
	must(db.MarkTaskDone(r.DB, next, "ok"))
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(err)
	if cur, _, _ := db.CurrentTask(r.DB, r.k(("bob"))); cur != held {
		t.Fatalf("current is T%d, want T%d back", cur, held)
	}
	if begun, _ := db.Begun(r.DB, held); !begun {
		t.Fatal("it came back no longer begun")
	}
}

func TestACommentNoticeToTheNewOwnerDoesNotCountAsTheTaskDelivered(t *testing.T) {
	r := newRig(t)
	r.register("bob")
	tid := r.newTask(r.k("human"), r.k(("bob")), "decide")
	bob := r.k(("bob"))
	r.must(db.EditTask(r.DB, tid, r.k(("human")), db.TaskEdit{Owner: &bob}))
	r.must(r.tellComment(r.DB, tid, r.k(("human")), "added", "go ahead", "", later)) // held for bob's digest, linked to the task
	r.must(r.SweepTaskQueue(r.clock))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k(("bob"))); !ok || cur != tid {
		t.Fatalf("the task was not delivered: current %d %v", cur, ok)
	}
}

// The founder's comment on a task an agent holds is that agent's to answer: the owner who opened it is not typed to as well, so two agents
// do not both answer it.
func TestTheFoundersCommentOnATaskAnAgentHoldsReachesOnlyTheHolder(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.newTask(r.k("alice"), r.k(("bob")), "decide") // held by alice, opened by bob
	r.AdvanceCurrentTask(r.DB, r.k(("alice")))
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, actor.OwnerKey, "added", "go with the first", "", later))
	if got := r.saysTo(r.k("alice")); len(got) != 1 {
		t.Fatalf("the holder was not told: %v", got)
	}
	if got := r.saysTo(r.k("bob")); len(got) != 0 {
		t.Fatalf("the owner was typed to as well: %v", got)
	}
}

// A retired holder keeps the tasks it owned, and cannot answer: the founder's comment on one reaches who the task answers to.
func TestTheFoundersCommentOnARetiredHoldersTaskReachesTheOwner(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	tid := r.newTask("gone", r.k(("bob")), "decide")
	r.term.typed = nil
	r.must(r.tellComment(r.DB, tid, actor.OwnerKey, "added", "who picks this up?", "", later))
	if got := r.saysTo(r.k("bob")); len(got) != 1 {
		t.Fatalf("the owner was not told: %v", got)
	}
}

// The founder's comment on a task they hold is an answer someone waits for: it is typed at once to the task's owner and its assignee, not held
// for a digest as an agent's comment is (T6340, T6370).
func TestTheFoundersCommentReachesTheTaskOwnerAtOnceWhileAnAgentsCommentWithNoAtIsNotTold(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.agentUp(r.k("alice"))
	tid := r.newTask(actor.OwnerKey, r.k(("bob")), "decide") // assigned to the founder, answered to bob
	r.must(r.tellComment(r.DB, tid, actor.OwnerKey, "added", "go with the first", "", later))
	if got := r.saysTo(r.k("bob")); len(got) != 1 || got[0] != "T1 comment by human: go with the first" {
		t.Fatalf("the founder's comment did not reach its owner: %v", got)
	}
	if left, _ := db.PendingNotices(r.DB, r.k(("bob"))); len(left) != 0 {
		t.Fatalf("it also waits in the digest: %v", left)
	}
	typed := len(r.term.typed)
	r.must(r.tellComment(r.DB, tid, r.k(("alice")), "added", "fyi", "", later))
	if len(r.term.typed) != typed {
		t.Fatalf("an agent's comment was typed at once: %q", r.term.typed)
	}
	if left, _ := db.PendingNotices(r.DB, r.k(("bob"))); len(left) != 0 {
		t.Fatalf("an agent's comment with no @ was held for a digest: %v", left)
	}
}

// A comment keeps which request told each reader, held for a digest or typed at once, so the comment can show who has read it.
func TestACommentKeepsTheTellItSentToEachReader(t *testing.T) {
	r := newRig(t)
	r.register("carol")
	r.agentUp(r.k("carol"))
	r.agentUp(r.k("bob"))
	tid := r.newTask(r.k("bob"), r.k(("carol")), "job")
	r.AdvanceCurrentTask(r.DB, r.k(("bob")))
	r.must(r.TellCommentSkipping(r.DB, tid, 8, r.k(("dave")), "added", "@bob look", "", later, nil))
	count := func(mid int64) int {
		var n int
		r.must(r.row("SELECT COUNT(*) FROM comment_tells WHERE comment_id = ?", mid).Scan(&n))
		return n
	}
	if count(8) == 0 {
		t.Fatalf("a typed tell is kept: %d", count(8))
	}
	r.must(r.TellCommentSkipping(r.DB, tid, 0, r.k(("dave")), "added", "unlinked", "", later, nil))
	var n int
	r.must(r.row("SELECT COUNT(*) FROM comment_tells WHERE comment_id = 0").Scan(&n))
	if n != 0 {
		t.Fatal("comment 0 keeps nothing")
	}
}

func TestSayNowWithNoticesCarriesTheWaitingNoticesAndMarksThemDigested(t *testing.T) {
	r := newRig(t)
	db.AddRequest(r.DB, db.NewRequest{Requester: db.NoticeRequester, Target: r.k(("bob")), Body: "T9 done by alice: ok", Kind: "say", Notice: true})
	r.SayNowWithNotices(r.DB, r.k(("bob")), "You hold T1.", db.News("held"))
	var body string
	if err := r.row("SELECT body FROM requests WHERE target = 'bob' AND body LIKE 'You hold T1.%'").Scan(&body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "T9 · alice · ok") {
		t.Fatalf("the say carries the digest: %q", body)
	}
	if left, _ := db.PendingNotices(r.DB, r.k(("bob"))); len(left) != 0 {
		t.Fatal("the carried notices stay pending")
	}
}

// A story waits on an open child of its own as on a blocker: its agent is moved on to the child, and back to the story once the child ends.
func TestAStoryWaitingOnItsOwnChildGivesItsAgentTheChild(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	story := r.newTask("bob", "alice", "the story")
	_, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob"))
	r.must(err)
	child, err := db.NewTask(r.DB, "a part", r.k("bob"), r.k("bob"), story, db.DefaultPriority, "", 0, "")
	r.must(err)
	_, err = db.SetTaskQueued(r.DB, child, r.k("bob"))
	r.must(err)
	r.must(r.SweepTaskQueue(r.clock))
	if cur, ok, _ := db.CurrentTask(r.DB, r.k("bob")); !ok || cur != child {
		t.Fatalf("bob holds T%d, not the child T%d", cur, child)
	}
	_, err = db.MarkTaskDone(r.DB, child, "sha")
	r.must(err)
	_, _, err = r.AdvanceCurrentTask(r.DB, r.k("bob"))
	r.must(err)
	if cur, ok, _ := db.CurrentTask(r.DB, r.k("bob")); !ok || cur != story {
		t.Fatalf("bob holds T%d, not the story T%d again", cur, story)
	}
}

// A draft whose blocker is done stays a draft: its owner is neither told nor given it until someone queues it.
func TestADraftWhoseBlockerIsDoneStaysADraft(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	blocker := r.newTask(r.k("alice"), r.k("alice"), "blocker")
	waiting, _ := db.NewTask(r.DB, "second", r.k("bob"), r.k("alice"), 0, db.DefaultPriority, "", 0, "")
	db.AddBlock(r.DB, waiting, blocker)
	r.done(blocker, "built")
	if _, err := r.ReleaseEndedBlockers(); err != nil {
		t.Fatal(err)
	}
	if st, _ := db.TaskState(r.DB, must(db.GetTask(r.DB, waiting))); st != "draft" || len(r.term.typed) != 0 {
		t.Fatalf("the draft is %s and bob was typed %q", st, r.term.typed)
	}
	if cur, _, _ := db.CurrentTask(r.DB, r.k("bob")); cur != 0 {
		t.Fatalf("bob was given T%d", cur)
	}
	r.ReleaseEndedBlockers() // a second sweep: the release is closed for this finish
	db.SetTaskQueued(r.DB, waiting, r.k("alice"))
	if _, _, err := r.AdvanceCurrentTask(r.DB, r.k("bob")); err != nil {
		t.Fatal(err)
	}
	r.ReleaseEndedBlockers()
	if cur, _, _ := db.CurrentTask(r.DB, r.k("bob")); cur != waiting {
		t.Fatalf("once queued, bob holds T%d, not T%d", cur, waiting)
	}
	if strings.Contains(strings.Join(r.term.typed, "\n"), "is unblocked") {
		t.Fatalf("a late unblock after the queue: %q", r.term.typed)
	}
}

// An agent waiting for its own subagents is still at its overdue task: it is neither pinged about it nor moved to the next.
func TestSweepLeavesAnOverdueHolderWhoseSubagentsRun(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	cur := r.beginCurrent(r.k("bob"), r.k("alice"), "the long one")
	r.overrun(cur)
	r.newTask(r.k("bob"), r.k("alice"), "the next one")
	r.Subagents = func(string) (int, int64) { return 1, r.clock }
	r.idleSweeps(2)
	if now, _, _ := db.CurrentTask(r.DB, r.k("bob")); now != cur || len(r.saysTo(r.k("bob"))) != 0 {
		t.Fatalf("current is T%d, want T%d kept and nothing said: %q", now, cur, r.saysTo(r.k("bob")))
	}
}
