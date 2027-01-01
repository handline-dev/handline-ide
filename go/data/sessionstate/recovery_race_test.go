package sessionstate_test

import (
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestRecoveryRefusesAChangedStop(t *testing.T) {
	for _, kind := range []string{"retry", "lift", "lift-and-end"} {
		t.Run(kind, func(t *testing.T) {
			q := open(t)
			if _, _, err := sessionstate.Failed(q, "a", sessionstate.Cause{Kind: verdict.StuckLogin, What: "login"}); err != nil {
				t.Fatal(err)
			}
			before, err := db.GetAgentState(q, "a")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sessionstate.Started(q, "a"); err != nil {
				t.Fatal(err)
			}
			if err := sessionstate.TurnStarted(q, "a", 0); err != nil {
				t.Fatal(err)
			}
			action := false
			var changed bool
			if kind == "retry" {
				changed, err = sessionstate.RetryIf(q, before, "retry", func(db.Q) error { action = true; return nil })
			} else {
				changed, err = sessionstate.LiftIf(q, before, "lift", kind == "lift-and-end", func(db.Q) error { action = true; return nil })
			}
			row, readErr := db.GetAgentState(q, "a")
			if err != nil || readErr != nil || changed || action || row.State != "RUNNING" {
				t.Fatalf("changed=%v action=%v row=%+v err=%v read=%v", changed, action, row, err, readErr)
			}
		})
	}
}

func TestRecoveryRefusesADifferentStop(t *testing.T) {
	q := open(t)
	if _, _, err := sessionstate.Failed(q, "a", sessionstate.Cause{Kind: verdict.StuckLogin, What: "login"}); err != nil {
		t.Fatal(err)
	}
	before, _ := db.GetAgentState(q, "a")
	if _, err := q.Exec("UPDATE agent_state SET stop_since=stop_since+1 WHERE agent='a'"); err != nil {
		t.Fatal(err)
	}
	changed, err := sessionstate.RetryIf(q, before, "retry", nil)
	if err != nil || changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
}

func TestRegistrationAndHandoffEndDoNotOverwriteATurn(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "RUNNING", 0, "working"); err != nil {
		t.Fatal(err)
	}
	created, err := sessionstate.RegisterIfMissing(q, "a")
	if err != nil || created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	ended, err := sessionstate.EndHandoffIf(q, "a", "late")
	if err != nil || ended {
		t.Fatalf("ended=%v err=%v", ended, err)
	}
	row, _ := db.GetAgentState(q, "a")
	if row.State != "RUNNING" {
		t.Fatalf("row=%+v", row)
	}
}

func TestHandoffTimeoutDoesNotCountAfterCompletionOrNewTurn(t *testing.T) {
	for _, running := range []bool{false, true} {
		t.Run(map[bool]string{false: "finished", true: "running"}[running], func(t *testing.T) {
			q := open(t)
			if err := sessiontest.Handoff(q, "h", "a", "", "context", 10); err != nil {
				t.Fatal(err)
			}
			rows, err := sessionstate.Ends(q)
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows=%v err=%v", rows, err)
			}
			if running {
				if err := sessiontest.Set(q, "a", "RUNNING", 0, "working"); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := q.Exec("DELETE FROM session_ends WHERE agent = 'a'"); err != nil {
					t.Fatal(err)
				}
			}
			outcome, _, err := sessionstate.ExpireHandoffEnd(q, rows[0], 15, 20, "failures")
			if err != nil {
				t.Fatal(err)
			}
			if running && outcome != "running" || !running && outcome != "" {
				t.Fatalf("outcome %q", outcome)
			}
			row, _ := db.GetAgentState(q, "a")
			if running && (row.State != "RUNNING" || row.StopTries != 0) {
				t.Fatalf("row=%+v", row)
			}
		})
	}
}
