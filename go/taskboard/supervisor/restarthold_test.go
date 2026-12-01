package supervisor

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func (r *rig) decideHandoff(agent string) {
	r.t.Helper()
	r.must(db.StartHandoff(r.DB, "h-"+agent, agent, "s1", "context", r.now()+90))
}

// A message sent between the handoff decision and the close is not typed at the old session: it waits, and the new session is told it first,
// with the line that says it arrived during the restart.
func TestAMessageBetweenTheHandoffDecisionAndTheCloseGoesToTheNewSession(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.decideHandoff(r.k("bob"))
	rid := r.founderSays(r.k("bob"), "are you there?")
	if got, _ := r.TellNow(r.DB, rid); !strings.Contains(r.named(got), "held while it restarts") {
		t.Fatalf("told at once: %q", got)
	}
	if ok, msg, _ := r.SendMessage(r.DB, r.k(("bob")), "a bare line"); !ok || strings.Contains(r.named(msg), "typed") {
		t.Fatalf("a pending line: %v %q", ok, msg)
	}
	if last := r.term.last(); last != "" {
		t.Fatalf("typed at the old session: %q", last)
	}
	// The handoff is released; the same message is now told, and only the held one has the line.
	r.must(db.AdvanceHandoff(r.DB, "h-"+r.k("bob"), "released", "done", ""))
	if got, _ := r.TellNow(r.DB, rid); got != "sent" {
		t.Fatal(got)
	}
	if last := r.term.last(); !strings.HasPrefix(last, arrivedDuringRestart) {
		t.Fatalf("no arrival line: %q", last)
	}
	if v, _ := db.Cursor(r.DB, arrivedKey(r.k("bob"), requestOp(rid))); v != 0 {
		t.Fatal("the arrival mark is kept after the message was written")
	}
	later := r.founderSays(r.k("bob"), "and now?")
	if got, _ := r.TellNow(r.DB, later); got != "sent" {
		t.Fatal(got)
	}
	if last := r.term.last(); strings.Contains(last, arrivedDuringRestart) {
		t.Fatalf("a message after the restart has the line: %q", last)
	}
}

func TestAHeldBatchAndAPendingLineAreToldWithTheArrivalLine(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.decideHandoff(r.k("bob"))
	r.task(r.k("bob"), r.k(("alice")), "a task")
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent {
		t.Fatal("the queue was told")
	}
	r.must(db.AdvanceHandoff(r.DB, "h-"+r.k("bob"), "released", "done", ""))
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); !sent {
		t.Fatal("the queue was not told once the handoff ended")
	}
	if last := r.term.last(); !strings.HasPrefix(last, arrivedDuringRestart) {
		t.Fatalf("a task: %q", last)
	}
	r.decideHandoff(r.k("bob"))
	r.SendMessage(r.DB, r.k(("bob")), "a bare line")
	r.must(db.AdvanceHandoff(r.DB, "h-"+r.k("bob"), "released", "done", ""))
	if sent, err := r.DeliverPending(r.DB, r.k(("bob"))); err != nil || !sent {
		t.Fatalf("%v %v", sent, err)
	}
	if last := r.term.last(); last != arrivedDuringRestart+"a bare line" {
		t.Fatalf("a pending line: %q", last)
	}
}

// A handoff row nobody finished holds for NoteWaitStaleS at most.
func TestAHandoffRowLeftOpenHoldsNoLongerThanTheCeiling(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.decideHandoff(r.k("bob"))
	r.clock += db.NoteWaitStaleS - 1
	if got, _ := r.TellNow(r.DB, r.ask(r.k("alice"), r.k(("bob")), "inside", "ask")); !strings.Contains(r.named(got), "held while it restarts") {
		t.Fatalf("not held inside the ceiling: %q", got)
	}
	r.clock += 2
	if got, _ := r.TellNow(r.DB, r.ask(r.k("alice"), r.k(("bob")), "past it", "ask")); got != "sent" {
		t.Fatalf("a stuck row still holds: %q", got)
	}
}

// A clear owed (the old session told it will be cleared) still holds: the row is released but the session is not yet closed.
func TestAMessageWhileAClearIsOwedGoesToTheNewSession(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(db.SetCursor(r.DB, "clear_owed:"+r.k("bob"), r.now()))
	rid := r.founderSays(r.k("bob"), "are you there?")
	if got, _ := r.TellNow(r.DB, rid); !strings.Contains(r.named(got), "held while it restarts") {
		t.Fatalf("told at once: %q", got)
	}
	if last := r.term.last(); last != "" {
		t.Fatalf("typed at the old session: %q", last)
	}
	r.must(db.ClearCursor(r.DB, "clear_owed:"+r.k("bob"))) // the clear went ahead
	if got, _ := r.TellNow(r.DB, rid); got != "sent" {
		t.Fatal(got)
	}
	if last := r.term.last(); !strings.HasPrefix(last, arrivedDuringRestart) {
		t.Fatalf("no arrival line: %q", last)
	}
	// a clear owed for longer than the ceiling holds nothing
	r.must(db.SetCursor(r.DB, "clear_owed:"+r.k("bob"), r.now()-db.NoteWaitStaleS-1))
	if got, _ := r.TellNow(r.DB, r.ask(r.k("alice"), r.k(("bob")), "past it", "ask")); got != "sent" {
		t.Fatalf("a stale clear holds: %q", got)
	}
}

// A message sent while a handoff trigger is deferred behind a running turn is not typed into that turn.
func TestAMessageWhileTheTriggerIsDeferredGoesToTheNewSession(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(db.MarkDeferred(r.DB, r.k(("bob")), r.now()))
	rid := r.founderSays(r.k("bob"), "are you there?")
	if got, _ := r.TellNow(r.DB, rid); !strings.Contains(r.named(got), "held while it restarts") {
		t.Fatalf("told at once: %q", got)
	}
	if last := r.term.last(); last != "" {
		t.Fatalf("typed into the running turn: %q", last)
	}
	r.must(db.ClearDeferred(r.DB, r.k(("bob"))))
	if got, _ := r.TellNow(r.DB, rid); got != "sent" {
		t.Fatal(got)
	}
	if last := r.term.last(); !strings.HasPrefix(last, arrivedDuringRestart) {
		t.Fatalf("no arrival line: %q", last)
	}
}

// A batch held and then told clears the mark of each of its requests, so one of them told alone later has no line.
func TestABatchClearsTheMarksOfEachRequestItTold(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.decideHandoff(r.k("bob"))
	a := r.task(r.k("bob"), r.k(("alice")), "first")
	b := r.task(r.k("bob"), r.k(("alice")), "second")
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); sent {
		t.Fatal("the queue was told")
	}
	r.must(db.AdvanceHandoff(r.DB, "h-"+r.k("bob"), "released", "done", ""))
	if sent, _ := r.DeliverQueued(r.DB, r.k(("bob"))); !sent {
		t.Fatal("the queue was not told")
	}
	for _, rid := range []int64{a, b} {
		if v, _ := db.Cursor(r.DB, arrivedKey(r.k("bob"), requestOp(rid))); v != 0 {
			t.Fatalf("request %d keeps its arrival mark after the batch was told", rid)
		}
	}
}

// A deferral kept past the ceiling holds nothing, and the tick firing the trigger again does not start the hold over.
func TestADeferralPastTheCeilingIsNotReArmedByTheNextTick(t *testing.T) {
	r := newRig(t)
	r.must(db.MarkDeferred(r.DB, r.k(("bob")), r.now()-db.NoteWaitStaleS-1))
	if held, _ := db.RestartHeld(r.DB, r.k(("bob")), r.now()); held {
		t.Fatal("a deferral past the ceiling holds")
	}
	r.must(db.MarkDeferred(r.DB, r.k(("bob")), r.now())) // the next tick defers the same trigger again
	if held, _ := db.RestartHeld(r.DB, r.k(("bob")), r.now()); held {
		t.Fatal("the next tick re-armed the hold")
	}
	r.must(db.ClearDeferred(r.DB, r.k(("bob"))))
	r.must(db.MarkDeferred(r.DB, r.k(("bob")), r.now())) // a new deferral after the mark was cleared holds again
	if held, _ := db.RestartHeld(r.DB, r.k(("bob")), r.now()); !held {
		t.Fatal("a new deferral does not hold")
	}
}

// A compact held until it runs (compact_at_task_end) keeps a request out of the running turn past the ceiling; the fresh session gets it.
func TestAMessageWhileACompactIsHeldStaysQueuedPastTheCeilingAndGoesToTheFreshSession(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	r.must(db.MarkDeferred(r.DB, r.k("bob"), r.now()-db.NoteWaitStaleS-1))
	r.must(db.MarkCompactDue(r.DB, r.k("bob"), r.now()-db.NoteWaitStaleS-1, true))
	rid := r.founderSays(r.k("bob"), "are you there?")
	if got, _ := r.TellNow(r.DB, rid); !strings.Contains(r.named(got), "held while it restarts") {
		t.Fatalf("told at once: %q", got)
	}
	if last := r.term.last(); last != "" {
		t.Fatalf("typed into the running turn: %q", last)
	}
	r.must(db.ClearDeferred(r.DB, r.k("bob")))
	if got, _ := r.TellNow(r.DB, rid); got != "sent" {
		t.Fatal(got)
	}
	if last := r.term.last(); !strings.HasPrefix(last, arrivedDuringRestart) {
		t.Fatalf("no arrival line: %q", last)
	}
}

// A task the cost pilot starts a fresh session for is not told to the session about to close; once it is no longer due, it is told.
func TestATaskWaitsForTheFreshSessionDueBeforeIt(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	due := true
	r.FreshHeld = func(db.Q, string, int64) (bool, error) { return due, nil }
	r.task(r.k("bob"), r.k("alice"), "a task")
	if sent, _ := r.DeliverQueued(r.DB, r.k("bob")); sent || r.term.last() != "" {
		t.Fatalf("told the session that is to close: %q", r.term.last())
	}
	due = false
	if sent, _ := r.DeliverQueued(r.DB, r.k("bob")); !sent {
		t.Fatal("not told once the fresh session is up")
	}
}

// A task handed on is marked send-now and told at once, mid-turn too; it waits for the fresh session as a queued one does. A message does not.
func TestAHandedOnTaskWaitsForTheFreshSessionButAMessageDoesNot(t *testing.T) {
	r := newRig(t)
	r.agentUp(r.k("bob"))
	due := true
	var asked []int64
	r.FreshHeld = func(_ db.Q, _ string, rid int64) (bool, error) { asked = append(asked, rid); return due, nil }
	rid := r.task("bob", "alice", "a task handed on")
	if _, err := r.DB.Exec("UPDATE requests SET send_now = 1 WHERE id = ?", rid); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.TellNow(r.DB, rid); got == "sent" || r.term.last() != "" || len(asked) != 1 || asked[0] != rid {
		t.Fatalf("told the session that is to close: %q %q %v", got, r.term.last(), asked)
	}
	if got, _ := r.TellNow(r.DB, r.ask(r.k("alice"), r.k("bob"), "a word", "ask")); got != "sent" {
		t.Fatalf("a message was held: %q", got)
	}
	due = false
	if got, _ := r.TellNow(r.DB, rid); got != "sent" {
		t.Fatalf("not told once the fresh session is up: %q", got)
	}
}
