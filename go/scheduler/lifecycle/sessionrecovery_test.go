package lifecycle

import (
	"database/sql"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/session"
)

// reopenReconciler creates a new reader over the persisted board, as a new daemon does.
func reopenReconciler(t *testing.T, previous *Reconciler) *Reconciler {
	t.Helper()
	var seq int
	var name, path string
	if err := previous.Q.QueryRow("PRAGMA database_list").Scan(&seq, &name, &path); err != nil {
		t.Fatal(err)
	}
	if err := previous.Q.(*sql.DB).Close(); err != nil {
		t.Fatal(err)
	}
	q, err := storetest.OpenAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	return &Reconciler{Q: q, Log: previous.Log, Ports: previous.Ports}
}

func TestRestartBetweenTerminalAndSessionProof(t *testing.T) {
	for _, alive := range []bool{false, true} {
		t.Run(map[bool]string{false: "no session", true: "session alive"}[alive], func(t *testing.T) {
			observation := session.Observed{TerminalAlive: ptr(true), SessionSeen: true}
			if alive {
				observation.SessionPID = ptr(42)
			}
			r, _ := newRec(t, map[string]session.Observed{"a": observation})
			if err := sessiontest.Set(r.Q, "a", "QUEUED", 0, "starting"); err != nil {
				t.Fatal(err)
			}
			if err := sessionstate.Terminal(r.Q, "a", "term1", "/wt"); err != nil {
				t.Fatal(err)
			}
			restarted := reopenReconciler(t, r)
			var actions []string
			if err := restarted.Sweep(&actions); err != nil {
				t.Fatal(err)
			}
			row, err := db.GetAgentState(restarted.Q, "a")
			if err != nil {
				t.Fatal(err)
			}
			if alive && (row.State != "IDLE" || row.Closed()) {
				t.Fatalf("alive: %+v", row)
			}
			if !alive && (row.State != "QUEUED" || !row.Closed()) {
				t.Fatalf("gone: %+v", row)
			}
		})
	}
}

func TestRestartDuringARetryRecognizesTheSession(t *testing.T) {
	r, _ := newRec(t, map[string]session.Observed{"a": {TerminalAlive: ptr(true), SessionSeen: true, SessionPID: ptr(42)}})
	if err := sessionstate.Terminal(r.Q, "a", "term1", "/wt"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sessionstate.Failed(r.Q, "a", sessionstate.Cause{Kind: verdict.StuckStart, What: "start failed"}); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Retry(r.Q, "a", "retry"); err != nil {
		t.Fatal(err)
	}
	restarted := reopenReconciler(t, r)
	var actions []string
	if err := restarted.Sweep(&actions); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(restarted.Q, "a")
	if err != nil || row.State != "IDLE" || row.StopKind.Valid {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestRestartDuringClosingContinuesTheHandoffDeadline(t *testing.T) {
	r, _ := newRec(t, nil)
	if err := sessionstate.HandoffStarted(r.Q, "a", "closing"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Q.Exec("INSERT INTO handoff(id, agent, trigger_kind, step, deadline, state, updated) VALUES('h','a','x','requested',4000,'in_flight',1)"); err != nil {
		t.Fatal(err)
	}
	restarted := reopenReconciler(t, r)
	if _, err := restarted.Reconcile(); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(restarted.Q, "a")
	if err != nil || row.State != "DEGRADED" || row.WakeAt.Int64 == 0 {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}
