package sessionstate_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestRecoveredHandoffHistoryUsesItsOwnCaptureOutcome(t *testing.T) {
	for _, test := range []struct {
		name, gap, state, detail string
	}{
		{"whole after earlier failure", "", "done", "closed"},
		{"partial capture", "could not read transcript", "degraded", "could not read transcript; closed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			request := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 10, Why: "context", AskedBy: "daemon", Next: "fresh"}
			end, _, err := sessionstate.AskEnd(q, request, sessionstate.EndAfterTurn)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := q.Exec("UPDATE agent_state SET stop_tries = 2 WHERE agent = 'a'"); err != nil {
				t.Fatal(err)
			}
			end, err = sessionstate.AdvanceEnd(q, *end, "ending", 11, 100, &test.gap, func(tx db.Q) error {
				return db.SetHandoff(tx, "a", "saved")
			})
			if err != nil || end == nil {
				t.Fatalf("capture=%+v: %v", end, err)
			}
			// Recovery reads the committed end again, without the capture's stack.
			end, err = sessionstate.CurrentEnd(q, "a")
			if err != nil || end == nil {
				t.Fatal(err)
			}
			end, err = sessionstate.ClaimEnd(q, *end)
			if err != nil || end == nil {
				t.Fatal(err)
			}
			finished, err := sessionstate.FinishHandoffEnd(q, *end, sessionstate.HandoffFinish{History: "closed"})
			history, readErr := db.LatestHandoff(q, "a")
			if err != nil || !finished || readErr != nil || history == nil || history.State != test.state || history.Detail.String != test.detail {
				t.Fatalf("finished=%v history=%+v err=%v read=%v", finished, history, err, readErr)
			}
			row, err := db.GetAgentState(q, "a")
			if err != nil || row.StopTries != 2 {
				t.Fatalf("row=%+v: %v", row, err)
			}
		})
	}
}

func TestTimedOutCaptureRecordsItsGapOnlyOnce(t *testing.T) {
	q := open(t)
	request := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 10, Deadline: 20, Why: "context", AskedBy: "daemon", Next: "fresh"}
	end, _, err := sessionstate.AskEnd(q, request, sessionstate.EndAfterTurn)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := sessionstate.ExpireHandoffEnd(q, *end, 21, 30, "handoff"); err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(q, "a")
	if _, _, err := sessionstate.ExpireHandoffEnd(q, *end, 22, 30, "handoff"); err != nil {
		t.Fatal(err)
	}
	again, _ := db.GetAgentState(q, "a")
	if row.StopTries != 1 || again.StopTries != row.StopTries {
		t.Fatalf("first=%+v again=%+v", row, again)
	}
	current, err := sessionstate.CurrentEnd(q, "a")
	if err != nil || current == nil || !current.RecordGap.Valid || !strings.Contains(current.RecordGap.String, "20") {
		t.Fatalf("end=%+v: %v", current, err)
	}
	if finished, err := sessionstate.FinishHandoffEnd(q, *current, sessionstate.HandoffFinish{History: "closed"}); err != nil || !finished {
		t.Fatalf("finish=%v: %v", finished, err)
	}
	history, err := db.LatestHandoff(q, "a")
	if err != nil || history == nil || history.State != "degraded" || !strings.Contains(history.Detail.String, "deadline passed at 20") {
		t.Fatalf("history=%+v: %v", history, err)
	}
}

func TestEndClaimRejectsAnOldRevisionOrAnotherEnd(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO session_ends(agent, id, step, step_at, why, asked_by, next) VALUES('a', 'first', 'saving_note', 10, 'context', 'daemon', 'fresh')"); err != nil {
		t.Fatal(err)
	}
	observed, err := sessionstate.CurrentEnd(q, "a")
	if err != nil || observed == nil {
		t.Fatalf("read: %+v %v", observed, err)
	}
	won, err := sessionstate.ClaimEnd(q, *observed)
	if err != nil || won == nil || won.Rev != observed.Rev+1 {
		t.Fatalf("first claim: %+v %v", won, err)
	}
	if lost, err := sessionstate.ClaimEnd(q, *observed); err != nil || lost != nil {
		t.Fatalf("stale claim: %+v %v", lost, err)
	}
	if _, err := q.Exec("UPDATE session_ends SET id = 'second', rev = ? WHERE agent = 'a'", won.Rev); err != nil {
		t.Fatal(err)
	}
	if lost, err := sessionstate.ClaimEnd(q, *won); err != nil || lost != nil {
		t.Fatalf("replaced end: %+v %v", lost, err)
	}
}

func TestAdvanceEndOwnsItsDatabaseWork(t *testing.T) {
	q := open(t)
	requested := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 10, Deadline: 100, Why: "context", AskedBy: "daemon", Next: "fresh"}
	first, _, err := sessionstate.AskEnd(q, requested, sessionstate.EndAfterTurn)
	if err != nil {
		t.Fatal(err)
	}
	fail := errors.New("record failed")
	if _, err := sessionstate.AdvanceEnd(q, *first, "ending", 11, 100, nil, func(tx db.Q) error {
		if err := db.SetHandoff(tx, "a", "partial"); err != nil {
			return err
		}
		return fail
	}); !errors.Is(err, fail) {
		t.Fatalf("failed work: %v", err)
	}
	current, err := sessionstate.CurrentEnd(q, "a")
	if err != nil || current.Rev != first.Rev || current.Step != "saving_note" {
		t.Fatalf("failed work advanced the end: %+v %v", current, err)
	}
	if note, err := db.GetHandoff(q, "a"); err != nil || note != "" {
		t.Fatalf("failed work kept record %q: %v", note, err)
	}
	advanced, err := sessionstate.AdvanceEnd(q, *first, "ending", 12, 100, nil, func(tx db.Q) error { return db.SetHandoff(tx, "a", "kept") })
	if err != nil || advanced == nil || advanced.Rev != first.Rev+1 {
		t.Fatalf("advance: %+v %v", advanced, err)
	}
	called := false
	lost, err := sessionstate.AdvanceEnd(q, *first, "ending", 13, 100, nil, func(db.Q) error { called = true; return nil })
	if err != nil || lost != nil || called {
		t.Fatalf("stale advance: %+v called=%v err=%v", lost, called, err)
	}
	if note, err := db.GetHandoff(q, "a"); err != nil || note != "kept" {
		t.Fatalf("record %q: %v", note, err)
	}
}

func TestFinishingALostHandoffWritesNothing(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "HANDOFF", 0, "saving"); err != nil {
		t.Fatal(err)
	}
	request := sessionstate.End{Agent: "a", ID: "first", Step: "ending", StepAt: 10, Deadline: 100, Why: "context", AskedBy: "daemon", Next: "fresh"}
	end, _, err := sessionstate.AskEnd(q, request, sessionstate.EndAfterTurn)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := db.GetAgentState(q, "a")
	mark, _ := db.EventMark(q)
	if _, err := sessionstate.ClaimEnd(q, *end); err != nil {
		t.Fatal(err)
	}
	called := false
	finished, err := sessionstate.FinishHandoffEnd(q, *end, sessionstate.HandoffFinish{
		Observed: row, HookMark: mark, Park: true, WakeAt: 20, Work: func(db.Q) error { called = true; return nil },
	})
	if err != nil || finished || called {
		t.Fatalf("finished=%v called=%v err=%v", finished, called, err)
	}
	row, _ = db.GetAgentState(q, "a")
	history, err := db.LatestHandoff(q, "a")
	if err != nil || history != nil || row.State != "HANDOFF" {
		t.Fatalf("history=%+v row=%+v err=%v", history, row, err)
	}
}

func TestHandoffEndDoesNotCoverANewTurn(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "IDLE", 0, "idle"); err != nil {
		t.Fatal(err)
	}
	observed, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	mark, err := db.EventMark(q)
	if err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.TurnStarted(q, "a", 0); err != nil {
		t.Fatal(err)
	}
	request := sessionstate.End{Agent: "a", ID: "handoff", Step: "saving_note", StepAt: 10, Why: "context", AskedBy: "daemon", Next: "fresh"}
	end, outcome, err := sessionstate.BeginHandoffEnd(q, observed, mark, request, "context full")
	if err != nil || end != nil || outcome != sessionstate.EndDropped {
		t.Fatalf("end=%+v outcome=%s err=%v", end, outcome, err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "RUNNING" {
		t.Fatalf("state=%+v err=%v", row, err)
	}
}

func TestMoveDoesNotCoverANewTurn(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "IDLE", 0, "idle"); err != nil {
		t.Fatal(err)
	}
	observed, _ := db.GetAgentState(q, "a")
	mark, _ := db.EventMark(q)
	if err := sessionstate.TurnStarted(q, "a", 0); err != nil {
		t.Fatal(err)
	}
	started, err := sessionstate.MoveStartedIf(q, observed, mark, "moving")
	if err != nil || started {
		t.Fatalf("started=%v: %v", started, err)
	}
	row, _ := db.GetAgentState(q, "a")
	if row.State != "RUNNING" {
		t.Fatalf("row=%+v", row)
	}
}

func TestOnlyOneRecoveryClaimsAnEnd(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO session_ends(agent, id, step, step_at, why, asked_by, next) VALUES('a', 'first', 'ending', 10, 'idle', 'daemon', 'nothing')"); err != nil {
		t.Fatal(err)
	}
	observed, err := sessionstate.CurrentEnd(q, "a")
	if err != nil || observed == nil {
		t.Fatalf("read: %+v %v", observed, err)
	}
	results := make(chan *sessionstate.End, 2)
	errors := make(chan error, 2)
	var ready sync.WaitGroup
	ready.Add(2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			ready.Done()
			<-start
			end, err := sessionstate.ClaimEnd(q, *observed)
			results <- end
			errors <- err
		}()
	}
	ready.Wait()
	close(start)
	wins := 0
	for range 2 {
		if end := <-results; end != nil {
			wins++
		}
		if err := <-errors; err != nil {
			t.Fatal(err)
		}
	}
	if wins != 1 {
		t.Fatalf("claims won: %d", wins)
	}
}

func TestOneEndPerAgentAndOnlyNamedSteps(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO session_ends(agent, id, step, step_at, why, asked_by, next) VALUES('a', 'first', 'waiting_turn', 10, 'idle', 'daemon', 'wait')"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO session_ends(agent, id, step, step_at, why, asked_by, next) VALUES('a', 'second', 'ending', 10, 'idle', 'daemon', 'wait')"); err == nil {
		t.Fatal("two ends for one agent were accepted")
	}
	if _, err := q.Exec("UPDATE session_ends SET step = 'unknown' WHERE agent = 'a'"); err == nil {
		t.Fatal("an unknown step was accepted")
	}
}

func TestEndRequestsChooseOneCause(t *testing.T) {
	for _, test := range []struct {
		name, firstBy, firstWhy, secondBy, secondWhy, outcome string
	}{
		{"person replaces daemon", "daemon", "usage", "p1", "restart", sessionstate.EndChanged},
		{"daemon cannot replace person", "p1", "restart", "daemon", "usage", sessionstate.EndDropped},
		{"later person wins", "p1", "stop", "p2", "restart", sessionstate.EndChanged},
		{"wall replaces context", "daemon", "context", "daemon", "usage", sessionstate.EndChanged},
		{"context cannot replace wall", "daemon", "usage", "daemon", "context", sessionstate.EndDropped},
		{"equal daemon causes do not restart", "daemon", "usage", "daemon", "login", sessionstate.EndDropped},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			first := sessionstate.End{Agent: "a", ID: "first", Step: "waiting_turn", StepAt: 10, Why: test.firstWhy, AskedBy: test.firstBy, Next: "fresh", NextUntil: 1}
			if _, outcome, err := sessionstate.AskEnd(q, first, sessionstate.EndAfterTurn); err != nil || outcome != sessionstate.EndBegan {
				t.Fatalf("first outcome=%q: %v", outcome, err)
			}
			second := sessionstate.End{Agent: "a", ID: "second", Step: "waiting_turn", StepAt: 20, Why: test.secondWhy, AskedBy: test.secondBy, Next: "resume", NextUntil: 2}
			end, outcome, err := sessionstate.AskEnd(q, second, sessionstate.EndNow)
			if err != nil || end == nil || outcome != test.outcome {
				t.Fatalf("outcome=%q end=%+v: %v", outcome, end, err)
			}
			if outcome == sessionstate.EndDropped && (end.ID != "first" || end.Rev != 1 || end.NextUntil != 1) {
				t.Fatalf("dropped request changed the first: %+v", end)
			}
			if outcome == sessionstate.EndChanged && (end.ID != "first" || end.Rev != 2 || end.Why != test.secondWhy || end.NextUntil != 2) {
				t.Fatalf("winner did not change the first: %+v", end)
			}
			if outcome == sessionstate.EndChanged && test.secondBy != "daemon" && end.Step != "stopping_turn" {
				t.Fatalf("person's now did not stop the turn: %+v", end)
			}
		})
	}
}

func TestRestartDuringStartingKeepsTheStart(t *testing.T) {
	q := open(t)
	first := sessionstate.End{Agent: "a", ID: "first", Step: "starting", StepAt: 10, Why: "restart", AskedBy: "p1", Next: "fresh"}
	if _, _, err := sessionstate.AskEnd(q, first, sessionstate.EndAfterTurn); err != nil {
		t.Fatal(err)
	}
	second := first
	second.ID, second.AskedBy, second.Next = "second", "p2", "resume"
	end, outcome, err := sessionstate.AskEnd(q, second, sessionstate.EndNow)
	if err != nil || outcome != sessionstate.EndDropped || end.Next != "fresh" {
		t.Fatalf("outcome=%s end=%+v err=%v", outcome, end, err)
	}
	second.Why, second.Next = "stop", "nothing"
	end, outcome, err = sessionstate.AskEnd(q, second, sessionstate.EndNow)
	if err != nil || outcome != sessionstate.EndChanged || end.Step != "starting" || end.Next != "nothing" {
		t.Fatalf("stop: outcome=%s end=%+v err=%v", outcome, end, err)
	}
}

func TestPersonMoveReplacesAnEndWithItsDestination(t *testing.T) {
	q := open(t)
	first := sessionstate.End{Agent: "a", ID: "first", Step: "saving_note", StepAt: 10, Why: "context", AskedBy: "daemon", Next: "fresh"}
	if _, _, err := sessionstate.AskEnd(q, first, sessionstate.EndAfterTurn); err != nil {
		t.Fatal(err)
	}
	second := first
	second.ID, second.AskedBy, second.Why = "second", "p1", "forced"
	second.NextModel = "model"
	end, outcome, err := sessionstate.AskEnd(q, second, sessionstate.EndNow, "account")
	if err != nil || outcome != sessionstate.EndChanged || end.Rev != 2 || end.Why != "forced" || end.NextAccount != "account" || end.NextModel != "model" {
		t.Fatalf("outcome=%s end=%+v err=%v", outcome, end, err)
	}
	end, err = sessionstate.CurrentEnd(q, "a")
	if err != nil || end == nil || end.NextAccount != "account" || end.NextModel != "model" {
		t.Fatalf("stored destination: end=%+v err=%v", end, err)
	}
}
