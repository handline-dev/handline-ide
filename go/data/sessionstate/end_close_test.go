package sessionstate

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

func TestEndProcessProofSurvivesCompetingStop(t *testing.T) {
	q := storetest.Open(t)
	requested := End{Agent: "a", ID: "one", Step: "ending", Why: "restart", AskedBy: "p1", Next: "resume"}
	end, _, err := AskEnd(q, requested, EndNow)
	if err != nil {
		t.Fatal(err)
	}
	end, err = KeepEndProcess(q, *end, 123, 10, 100, "session", "pane", "resume", "")
	if err != nil || end == nil {
		t.Fatalf("process: %+v, %v", end, err)
	}
	if deleted, err := DeleteEnd(q, *end); err != nil || deleted {
		t.Fatalf("live pid was deleted: %v, %v", deleted, err)
	}
	stop := End{Agent: "a", ID: "later", Step: "ending", Why: "stop", AskedBy: "p1", Next: "nothing"}
	changed, outcome, err := AskEnd(q, stop, EndNow)
	if err != nil || outcome != EndChanged || changed.PID != 123 || changed.ResumeSession != "resume" {
		t.Fatalf("stop: %+v %s %v", changed, outcome, err)
	}
	worked := false
	if _, won, err := CloseEnd(q, *end, 20, 0, "", "", func(_ db.Q, current End) error { worked = current.Why == "stop"; return nil }, nil); err != nil || !won || !worked {
		t.Fatalf("stop finish: %v, %v, work %v", won, err, worked)
	}
	if current, err := CurrentEnd(q, "a"); err != nil || current == nil || current.Step != "starting" || current.Next != "nothing" {
		t.Fatalf("stop was not retained: %+v, %v", current, err)
	}
}

func TestStoppedStartKeepsItsOpenedSession(t *testing.T) {
	q := storetest.Open(t)
	end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "starting", Why: "restart", AskedBy: "p1", Next: "resume"}, EndNow)
	if err != nil {
		t.Fatal(err)
	}
	_, outcome, err := AskEnd(q, End{Agent: "a", ID: "two", Step: "starting", Why: "stop", AskedBy: "p1", Next: "nothing"}, EndNow)
	if err != nil || outcome != EndChanged {
		t.Fatalf("stop: %s %v", outcome, err)
	}
	stopped, err := CompleteEndStart(q, "a", end, 5, nil, "opened-session")
	if err != nil || !stopped {
		t.Fatalf("complete: %v %v", stopped, err)
	}
	current, err := CurrentEnd(q, "a")
	if err != nil || current == nil || current.Step != "ending" || current.SessionID != "opened-session" {
		t.Fatalf("end: %+v %v", current, err)
	}
}

func TestRestartAfterPendingStopWins(t *testing.T) {
	q := storetest.Open(t)
	_, _, err := AskEnd(q, End{Agent: "a", ID: "stop", Step: "starting", Why: "stop", AskedBy: "p1", Next: "nothing"}, EndNow)
	if err != nil {
		t.Fatal(err)
	}
	end, outcome, err := AskEnd(q, End{Agent: "a", ID: "restart", Step: "starting", Why: "restart", AskedBy: "p1", Next: "resume"}, EndNow)
	if err != nil || outcome != EndChanged || end.Next != "resume" {
		t.Fatalf("restart: %+v %s %v", end, outcome, err)
	}
}

func TestCloseEndRetriesNewWaitAndRollsBackFailedWork(t *testing.T) {
	q := storetest.Open(t)
	if err := Terminal(q, "a", "pane", ""); err != nil {
		t.Fatal(err)
	}
	end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "ending", StepAt: 100, Why: "context", AskedBy: "daemon", Next: "wait"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	end, err = KeepEndProcess(q, *end, 123, 10, 22000, "session", "pane", "resume", "")
	if err != nil || end == nil {
		t.Fatalf("process: %+v %v", end, err)
	}
	changed, err := ClaimEnd(q, *end)
	if err != nil || changed == nil {
		t.Fatalf("claim: %+v %v", changed, err)
	}
	if _, won, err := CloseEnd(q, *end, 200, 300, "", "", nil, nil); err != nil || won {
		t.Fatalf("old wait: %v %v", won, err)
	}
	failed := errors.New("park failed")
	if _, won, err := CloseEnd(q, *changed, 200, 300, "", "", nil, func(db.Q, End) error { return failed }); !errors.Is(err, failed) || won {
		t.Fatalf("failed park: %v %v", won, err)
	}
	current, err := CurrentEnd(q, "a")
	if err != nil || current == nil || current.PID != 123 || current.Rev != changed.Rev {
		t.Fatalf("rollback: %+v %v", current, err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row == nil || row.Closed() {
		t.Fatalf("close was not rolled back: %+v %v", row, err)
	}
}

func TestCloseEndRetainsHandoffStartAfterNotice(t *testing.T) {
	q := storetest.Open(t)
	if err := Terminal(q, "a", "pane", ""); err != nil {
		t.Fatal(err)
	}
	end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "ending", StepAt: 100, Why: "context", AskedBy: "daemon", Next: "nothing"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	if _, err := q.Exec("UPDATE session_ends SET record_gap='' WHERE agent='a'"); err != nil {
		t.Fatal(err)
	}
	end, err = CurrentEnd(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	end, err = KeepEndProcess(q, *end, 123, 10, 22000, "session", "pane", "", "")
	if err != nil || end == nil {
		t.Fatalf("process: %+v %v", end, err)
	}
	end, err = TellEndProcess(q, *end, nil)
	if err != nil || end == nil || end.Deadline != 0 {
		t.Fatalf("notice: %+v %v", end, err)
	}
	if _, won, err := CloseEnd(q, *end, 23000, 0, "", "", nil, nil); err != nil || !won {
		t.Fatalf("close: %v %v", won, err)
	}
	var deadline int64
	if err := q.QueryRow("SELECT deadline FROM handoff WHERE id='one'").Scan(&deadline); err != nil || deadline != 190 {
		t.Fatalf("history deadline %d: %v", deadline, err)
	}
}

func TestCloseEndKeepsCutOffAcrossStopAndRollback(t *testing.T) {
	q := storetest.Open(t)
	if err := Terminal(q, "a", "pane", ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHandoff(q, "a", "record"); err != nil {
		t.Fatal(err)
	}
	end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "ending", StepAt: 100, Why: "context", AskedBy: "daemon", Next: "wait"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	end, err = KeepEndProcess(q, *end, 123, 10, 22000, "session", "pane", "resume", "\n\n## Cut off by the clear\nwork stopped")
	if err != nil || end == nil {
		t.Fatalf("process: %+v %v", end, err)
	}
	stop := End{Agent: "a", ID: "stop", Step: "ending", Why: "stop", AskedBy: "p1", Next: "nothing"}
	changed, outcome, err := AskEnd(q, stop, EndNow)
	if err != nil || outcome != EndChanged || changed.CutOff != end.CutOff {
		t.Fatalf("stop: %+v %s %v", changed, outcome, err)
	}
	failure := errors.New("close event failed")
	if _, won, err := CloseEnd(q, *end, 200, 0, "", "", func(db.Q, End) error { return failure }, nil); !errors.Is(err, failure) || won {
		t.Fatalf("failed close: %v %v", won, err)
	}
	if record, err := db.GetHandoff(q, "a"); err != nil || record != "record" {
		t.Fatalf("rollback record: %q %v", record, err)
	}
	if _, won, err := CloseEnd(q, *end, 200, 0, "", "", nil, nil); err != nil || !won {
		t.Fatalf("close: %v %v", won, err)
	}
	if record, err := db.GetHandoff(q, "a"); err != nil || record != "record\n\n## Cut off by the clear\nwork stopped" {
		t.Fatalf("record: %q %v", record, err)
	}
}

func TestRunnerCloseKeepsResumeAndRefusedCloseDropsCutOff(t *testing.T) {
	q := storetest.Open(t)
	if err := Terminal(q, "a", "runner-pane", ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetHandoff(q, "a", "record"); err != nil {
		t.Fatal(err)
	}
	end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "ending", StepAt: 100, Why: "context", AskedBy: "daemon", Next: "nothing"}, EndNow)
	if err != nil || end == nil {
		t.Fatalf("ask: %+v %v", end, err)
	}
	end, err = KeepEndProcess(q, *end, 0, 0, 22000, "session", "runner-pane", "resume", "\ncut off")
	if err != nil || end == nil {
		t.Fatalf("process: %+v %v", end, err)
	}
	end, err = CurrentEnd(q, "a")
	if err != nil || end.ResumeSession != "resume" || end.CutOff != "\ncut off" {
		t.Fatalf("recovered: %+v %v", end, err)
	}
	end, err = ReleaseEndProcess(q, *end)
	if err != nil || end == nil || end.ResumeSession != "" || end.CutOff != "" {
		t.Fatalf("refused: %+v %v", end, err)
	}
	if record, err := db.GetHandoff(q, "a"); err != nil || record != "record" {
		t.Fatalf("record after refusal: %q %v", record, err)
	}
	end, err = KeepEndProcess(q, *end, 0, 0, 22000, "session", "runner-pane", "resume", "")
	if err != nil || end == nil {
		t.Fatalf("retry: %+v %v", end, err)
	}
	if _, won, err := CloseEnd(q, *end, 200, 0, "", "", nil, nil); err != nil || !won {
		t.Fatalf("close: %v %v", won, err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row == nil || row.ResumeSession.String != "resume" {
		t.Fatalf("resume: %+v %v", row, err)
	}
	if record, err := db.GetHandoff(q, "a"); err != nil || record != "record" {
		t.Fatalf("record after retry: %q %v", record, err)
	}
}

func TestCloseEndWritesHistoryAndNextOnce(t *testing.T) {
	for _, next := range []string{"nothing", "wait", "fresh", "resume"} {
		for _, gap := range []sql.NullString{{}, {Valid: true}, {String: "missing note", Valid: true}} {
			t.Run(fmt.Sprintf("%s/%v/%s", next, gap.Valid, gap.String), func(t *testing.T) {
				q := storetest.Open(t)
				if err := Terminal(q, "a", "pane", ""); err != nil {
					t.Fatal(err)
				}
				end, _, err := AskEnd(q, End{Agent: "a", ID: "one", Step: "ending", StepAt: 100, Why: "context", AskedBy: "daemon", Next: next}, EndNow)
				if err != nil || end == nil {
					t.Fatalf("ask: %+v, %v", end, err)
				}
				if _, err := q.Exec("UPDATE session_ends SET record_gap=? WHERE agent='a'", gap); err != nil {
					t.Fatal(err)
				}
				end, err = CurrentEnd(q, "a")
				if err != nil {
					t.Fatal(err)
				}
				end, err = KeepEndProcess(q, *end, 123, 10, 22000, "session", "pane", "resume", "")
				if err != nil || end == nil {
					t.Fatalf("process: %+v, %v", end, err)
				}
				_, won, err := CloseEnd(q, *end, 200, 300, "", "parked", nil, nil)
				if err != nil || !won {
					t.Fatalf("close: %v, %v", won, err)
				}
				if _, won, err := CloseEnd(q, *end, 200, 300, "", "parked", nil, nil); err != nil || won {
					t.Fatalf("duplicate close: %v, %v", won, err)
				}
				var count, deadline int64
				var outcome string
				if err := q.QueryRow("SELECT COUNT(*),COALESCE(MAX(deadline),0),COALESCE(MAX(state),'') FROM handoff WHERE agent='a'").Scan(&count, &deadline, &outcome); err != nil {
					t.Fatal(err)
				}
				wantCount := int64(0)
				if gap.Valid {
					wantCount = 1
				}
				if count != wantCount || gap.Valid && (deadline != 190 || outcome != map[bool]string{true: "degraded", false: "done"}[gap.String != ""]) {
					t.Fatalf("history: count=%d deadline=%d outcome=%s", count, deadline, outcome)
				}
				current, err := CurrentEnd(q, "a")
				if err != nil || (current != nil) != (next == "fresh" || next == "resume") {
					t.Fatalf("next: %+v, %v", current, err)
				}
				if current != nil && (current.Step != "starting" || current.RecordGap.Valid || current.PID != 0) {
					t.Fatalf("starting: %+v", current)
				}
			})
		}
	}
}

func TestFreshRestartKeepsTheClosingConversationUntilPidIsGone(t *testing.T) {
	q := storetest.Open(t)
	end, _, err := AskEnd(q, End{Agent: "a", ID: "close", Step: "ending", Why: "idle", AskedBy: "daemon", Next: "nothing"}, EndNow)
	if err != nil {
		t.Fatal(err)
	}
	end, err = KeepEndProcess(q, *end, 123, 10, 100, "session", "pane", "session", "")
	if err != nil || end == nil {
		t.Fatalf("process: %+v, %v", end, err)
	}
	requested := End{Agent: "a", ID: "restart", Step: "ending", Why: "restart", AskedBy: "p1", Next: "fresh", Start: `{"fresh":true}`}
	end, outcome, err := AskEnd(q, requested, EndNow)
	if err != nil || outcome != EndChanged || end.ResumeSession != "session" || end.PID != 123 {
		t.Fatalf("restart: %+v, %s, %v", end, outcome, err)
	}
}
