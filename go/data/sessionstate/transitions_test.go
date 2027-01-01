package sessionstate_test

import (
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

func TestTerminalDoesNotChangeTheQueuedWord(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "QUEUED", 0, "starting"); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "QUEUED" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestUpKeepsQueuedWhenStopRemains(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sessionstate.Failed(q, "a", sessionstate.Cause{Kind: verdict.StuckLogin, What: "login"}); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Retry(q, "a", "retry"); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Up(q, "a"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "QUEUED" || !row.StopKind.Valid {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestSessionUpMakesAQueuedAgentIdle(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(q, "a", "QUEUED", 10, "moving"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(q, "a", "session")
	if err := sessionstate.Up(q, "a"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "IDLE" || row.ParkReason.Valid || row.Closed() {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestMovedKeepsAnOpenIdleSessionIdle(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionstate.Moved(q, "a", "moved"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "IDLE" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestUpOnAnUnclosedQueuedSessionKeepsItsTell(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(q, "a", "QUEUED", 0, "starting"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCursor(q, "notify:a", 12); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Up(q, "a"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "IDLE" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
	if told, err := db.Cursor(q, "notify:a"); err != nil || told != 12 {
		t.Fatalf("told=%d err=%v", told, err)
	}
}

func TestMovedLeavesAQueuedOpenSessionStarting(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(q, "a", "QUEUED", 0, "starting"); err != nil {
		t.Fatal(err)
	}
	if _, err := sessionstate.Moved(q, "a", "moved"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "QUEUED" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestTurnEndDoesNotChangeAnAgentWithoutATurn(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "PARKED", 50, "waiting"); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.TurnEnded(q, "a", "late end"); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "PARKED" || row.WakeAt.Int64 != 50 {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestALateMoveDoesNotOverwriteANewTurn(t *testing.T) {
	q := open(t)
	if err := sessiontest.Set(q, "a", "PARKED", 2000, "waiting"); err != nil {
		t.Fatal(err)
	}
	before, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.TurnStarted(q, "a", 0); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.MoveEndsWait(q, "a", "moving", 1000); err != nil {
		t.Fatal(err)
	}
	restored, err := sessionstate.SwitchFailed(q, before, before)
	if err != nil || restored {
		t.Fatalf("restored=%v err=%v", restored, err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "RUNNING" || row.ParkReason.Valid || row.WakeAt.Valid {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}

func TestAWakeDoesNotOverwriteANewTurnOrChangedDeadline(t *testing.T) {
	for _, changed := range []string{"turn", "deadline"} {
		t.Run(changed, func(t *testing.T) {
			q := open(t)
			if err := sessionstate.HandedOff(q, "a", 50, verdict.ParkWall, "waiting"); err != nil {
				t.Fatal(err)
			}
			expected, err := db.GetAgentState(q, "a")
			if err != nil {
				t.Fatal(err)
			}
			if changed == "turn" {
				if err := sessionstate.TurnStarted(q, "a", 0); err != nil {
					t.Fatal(err)
				}
			} else if err := sessionstate.HandedOff(q, "a", 100, verdict.ParkWall, "waiting"); err != nil {
				t.Fatal(err)
			}
			before, err := db.GetAgentState(q, "a")
			if err != nil {
				t.Fatal(err)
			}
			const workWaiting = true
			state, err := sessionstate.WakeDue(q, "a", "due", expected, workWaiting)
			if err != nil || state != "" {
				t.Fatalf("state=%q err=%v", state, err)
			}
			after, err := db.GetAgentState(q, "a")
			if err != nil || *after != *before {
				t.Fatalf("before=%+v after=%+v err=%v", before, after, err)
			}
		})
	}
}

func TestAFailedSwitchDoesNotOverwriteALateSession(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "", "/w"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(q, "a", "PARKED", 2000, "waiting"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(q, "a", "old")
	before, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	mark, err := db.EventMark(q)
	if err != nil {
		t.Fatal(err)
	}
	if started, err := sessionstate.MoveStartedIf(q, before, mark, "moving"); err != nil || !started {
		t.Fatal(err)
	}
	if err := sessionstate.Terminal(q, "a", "new-pane", "/w"); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Up(q, "a"); err != nil {
		t.Fatal(err)
	}
	observed, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	restored, err := sessionstate.SwitchFailed(q, before, observed)
	if err != nil || restored {
		t.Fatalf("restored=%v err=%v", restored, err)
	}
	after, err := db.GetAgentState(q, "a")
	if err != nil || *after != *observed {
		t.Fatalf("observed=%+v after=%+v err=%v", observed, after, err)
	}
}

func TestPromptFromBeforeCloseDoesNotStartATurn(t *testing.T) {
	q := open(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/w"); err != nil {
		t.Fatal(err)
	}
	sessiontest.Close(q, "a", "session")
	if err := sessionstate.TurnStarted(q, "a", 999); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(q, "a")
	if err != nil || row.State != "IDLE" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}
