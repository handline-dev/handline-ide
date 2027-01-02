package sessionstate

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/kit/storetest"
)

func TestEveryTransitionNamesAStepOrRefusal(t *testing.T) {
	states := []string{rowstate.Idle, rowstate.Queued, rowstate.Running, rowstate.Handoff, rowstate.Degraded, rowstate.Parked, rowstate.Stalled}
	events := []event{promptTaken, toolUsed, turnEnded, moveLanded, sessionUp, registered, handoffBegun, handoffEnded, handoffTimedOut, handoffCompleted, moveBegun, endStarting, stallLifted, retryRequested, wakeWithWork, wakeWithoutWork, sessionEnded, sessionDropped, machineGone, stopRaised, stopEnded, stopFailed, terminalRecorded, terminalMoved, moveWaitEnded, switchFailed, startDropped}
	if len(events) != len(transitionRules) {
		t.Fatalf("listed %d events, table has %d", len(events), len(transitionRules))
	}
	for _, event := range events {
		for _, state := range states {
			for _, open := range []bool{false, true} {
				result, ok := transitionTable[event][position{state, open}]
				if !ok || result.state != "" && result.refusal != "" {
					t.Fatalf("event %q, state %q, open %v: %+v, found %v", event, state, open, result, ok)
				}
			}
		}
	}
}

func TestEventWritersFollowTheTable(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	states := []string{rowstate.Idle, rowstate.Queued, rowstate.Running, rowstate.Handoff, rowstate.Degraded, rowstate.Parked, rowstate.Stalled}
	for event := range transitionRules {
		for _, state := range states {
			for _, open := range []bool{false, true} {
				if _, err := q.Exec("DELETE FROM agent_state WHERE agent = 'a'"); err != nil {
					t.Fatal(err)
				}
				terminal := ""
				if open {
					terminal = "pane"
				}
				if _, err := q.Exec("INSERT INTO agent_state(agent,state,terminal,wake_at,park_reason,updated) VALUES('a',?,?,2000,'wall',1)", state, db.NullStr(terminal)); err != nil {
					t.Fatal(err)
				}
				if event == stopEnded {
					if _, err := q.Exec("UPDATE agent_state SET stop_kind='start',stop_tries=1 WHERE agent='a'"); err != nil {
						t.Fatal(err)
					}
				}
				before, err := db.GetAgentState(q, "a")
				if err != nil {
					t.Fatal(err)
				}
				result := decide(event, before)
				if err := applyTestEvent(q, event, before); err != nil {
					t.Fatalf("%s %s %v: %v", event, state, open, err)
				}
				after, err := db.GetAgentState(q, "a")
				if err != nil || after == nil {
					t.Fatalf("%s %s %v: row=%+v err=%v", event, state, open, after, err)
				}
				want := state
				if result.refusal == "" && result.state != "" {
					want = result.state
				}
				if after.State != want {
					t.Fatalf("%s %s %v: got %s, want %s", event, state, open, after.State, want)
				}
				if result.refusal != "" && *after != *before {
					t.Fatalf("%s %s %v: refusal changed row", event, state, open)
				}
			}
		}
	}
}

func applyTestEvent(q db.Q, e event, before *db.AgentState) error {
	const workWaiting = true
	const noWorkWaiting = false
	switch e {
	case promptTaken:
		return TurnStarted(q, "a", 0)
	case toolUsed:
		return ToolUsed(q, "a")
	case turnEnded:
		return TurnEnded(q, "a", "end")
	case moveLanded:
		_, err := Moved(q, "a", "moved")
		return err
	case sessionUp:
		return Up(q, "a")
	case registered:
		return Registered(q, "a")
	case handoffBegun:
		return HandoffStarted(q, "a", "handoff")
	case handoffEnded:
		return HandoffEnded(q, "a", "handoff")
	case handoffTimedOut:
		return HandoffTimedOut(q, "a", 100, "timeout")
	case handoffCompleted:
		return HandedOff(q, "a", 100, verdict.ParkWall, "parked")
	case moveBegun:
		return change(q, "a", moveBegun, 0, string(verdict.ParkMoving), "moving")
	case endStarting:
		return change(q, "a", endStarting, 0, "", "starting")
	case stallLifted:
		return StallLifted(q, "a", "lifted")
	case retryRequested:
		return Retry(q, "a", "retry")
	case wakeWithWork:
		_, err := WakeDue(q, "a", "due", before, workWaiting)
		return err
	case wakeWithoutWork:
		_, err := WakeDue(q, "a", "due", before, noWorkWaiting)
		return err
	case sessionEnded:
		return Ended(q, "a", "session", "ended")
	case sessionDropped:
		return Dropped(q, "a", "dropped")
	case machineGone:
		return MachineGone(q, "a", "gone")
	case stopRaised:
		_, _, err := Failed(q, "a", Cause{Kind: verdict.StuckLogin, What: "login"})
		return err
	case stopEnded:
		_, err := Started(q, "a")
		return err
	case stopFailed:
		_, _, err := Failed(q, "a", Cause{Kind: verdict.StuckStart, What: "start"})
		return err
	case terminalRecorded:
		return Terminal(q, "a", "pane", "/w")
	case terminalMoved:
		return TerminalMoved(q, "a", "pane")
	case moveWaitEnded:
		return MoveEndsWait(q, "a", "moving", 1000)
	case startDropped:
		return change(q, "a", startDropped, 0, "", "no start")
	case switchFailed:
		_, err := SwitchFailed(q, before, before)
		return err
	}
	return nil
}
