package turns

import (
	"encoding/json"
	"os"
	"sync/atomic"
	"testing"
)

const recordLive = true

func TestRecordRecoveryStopsAtTheFirstHook(t *testing.T) {
	tracker := &Tracker{}
	if !tracker.Recover("agent", Working, recordLive) || tracker.State("agent") != Working {
		t.Fatal("a live busy record did not restore the turn")
	}
	if !tracker.Recover("agent", Idle, recordLive) || tracker.State("agent") != Idle || tracker.ViewOf("agent").BgKnown {
		t.Fatal("an idle record did not update the turn with background unknown")
	}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{}, 1)
	if tracker.Recover("agent", Idle, recordLive) || tracker.State("agent") != Working {
		t.Fatal("a record overwrote a later hook")
	}
}

func TestANewLaunchDoesNotInheritTheOldTurnsBackground(t *testing.T) {
	tracker := &Tracker{}
	tracker.Hook("agent", "Stop", map[string]any{"handline_launch": "old", "background_tasks": []any{}}, 10)
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new"}, 10)
	view := tracker.ViewOf("agent")
	if view.Launch != "new" || view.State != Working || view.BgKnown {
		t.Fatalf("new launch inherited old view: %+v", view)
	}
}

func TestPreparedFencesOldHooksAndTranscriptCallbacks(t *testing.T) {
	tracker := &Tracker{}
	tracker.Prepared("agent", "old")
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "old"}, 1)
	old := tracker.TurnMark("agent")
	tracker.Prepared("agent", "new")
	for _, event := range []string{"Stop", "SessionEnd", "UserPromptSubmit"} {
		tracker.Hook("agent", event, map[string]any{"handline_launch": "old"}, 2)
		tracker.Hook("agent", event, map[string]any{}, 2)
	}
	if tracker.State("agent") != Unknown {
		t.Fatal("old hook changed a prepared launch")
	}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new"}, 2)
	tracker.InterruptTurn("agent", old)
	tracker.interruptAt("agent", old.Epoch)
	tracker.calledAt("agent", &Doing{Text: "old"}, &Doing{Text: "old"}, old.Epoch)
	if view := tracker.ViewOf("agent"); view.State != Working || view.Doing != nil {
		t.Fatalf("old callback changed new turn: %+v", view)
	}
	tracker.Hook("agent", "Stop", map[string]any{"handline_launch": "new"}, 3)
	if tracker.State("agent") != Idle {
		t.Fatal("new launch was not heard")
	}
}

func TestPidLookupCannotOutliveItsLaunch(t *testing.T) {
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	tracker := &Tracker{}
	tracker.OnEnd(func(string) int { close(entered); <-release; return os.Getpid() }, nil)
	tracker.Prepared("agent", "old")
	mark := tracker.TurnMark("agent")
	go func() { tracker.watchPid("agent", mark.Epoch); close(done) }()
	<-entered
	tracker.Prepared("agent", "new")
	close(release)
	<-done
	tracker.mu.Lock()
	pid := tracker.get("agent").pid
	tracker.mu.Unlock()
	if pid != 0 {
		t.Fatalf("old pid was recorded: %d", pid)
	}
}

func TestUnnotedLaunchChangeFencesEarlierCallbacks(t *testing.T) {
	tracker := &Tracker{}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "old"}, 1)
	old := tracker.TurnMark("agent")
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new"}, 2)
	tracker.interruptAt("agent", old.Epoch)
	tracker.calledAt("agent", &Doing{Text: "old"}, &Doing{Text: "old"}, old.Epoch)
	if view := tracker.ViewOf("agent"); view.State != Working || view.Launch != "new" || view.Doing != nil {
		t.Fatalf("old callback changed new turn: %+v", view)
	}
}

func TestUnnotedLaunchChangeFencesAnEarlierPidLookup(t *testing.T) {
	tracker := &Tracker{}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "old"}, 1)
	old := tracker.TurnMark("agent")
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	tracker.OnEnd(func(string) int {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
			return os.Getpid()
		}
		return 0
	}, nil)
	go func() { tracker.watchPid("agent", old.Epoch); close(done) }()
	<-entered
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new"}, 2)
	close(release)
	<-done
	tracker.mu.Lock()
	pid := tracker.get("agent").pid
	tracker.mu.Unlock()
	if pid != 0 {
		t.Fatalf("old pid survived the launch change: %d", pid)
	}
}

func TestInferredFailureEndsOnlyItsOwnTurn(t *testing.T) {
	tracker := &Tracker{}
	tracker.Prepared("agent", "new")
	failure := func(id string) {
		tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": id}, 10)
	}
	failure("old")
	if tracker.State("agent") != Unknown {
		t.Fatal("failure ended a launch before its first prompt")
	}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new", "turn_id": "second"}, 10)
	failure("first")
	if tracker.State("agent") != Working {
		t.Fatal("old failure ended a newer turn")
	}
	failure("second")
	if tracker.State("agent") != Idle {
		t.Fatal("matching failure did not end its turn")
	}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new", "turn_id": "third"}, 10)
	tracker.Hook("agent", "StopFailure", map[string]any{"handline_launch": "new"}, 10)
	if tracker.State("agent") != Idle {
		t.Fatal("a real StopFailure was dropped")
	}
}

func TestRestartedTrackerRequiresProofForAnInferredFailure(t *testing.T) {
	for _, proved := range []bool{false, true} {
		tracker := &Tracker{}
		tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": "turn", "turn_proven": proved, "turn_proof_mark": tracker.TurnMark("agent")}, 10)
		want := Unknown
		if proved {
			want = Idle
		}
		if got := tracker.State("agent"); got != want {
			t.Fatalf("proved=%v state=%v", proved, got)
		}
	}
}

func TestLegacyPromptInvalidatesAnEarlierFailureProof(t *testing.T) {
	tracker := &Tracker{}
	mark := tracker.TurnMark("agent")
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{}, 10)
	tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": "old", "turn_proven": true, "turn_proof_mark": mark}, 10)
	if tracker.State("agent") != Working {
		t.Fatal("a stale proof ended a newer legacy prompt")
	}
}

func TestToolUseInvalidatesAnEarlierFailureProof(t *testing.T) {
	tracker := &Tracker{}
	tracker.Hook("agent", "Stop", map[string]any{"background_tasks": []any{}}, 10)
	mark := tracker.TurnMark("agent")
	tracker.Hook("agent", "PostToolUse", map[string]any{}, 11)
	if tracker.State("agent") != Working {
		t.Fatal("tool use did not reopen the turn")
	}
	tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": "old", "turn_proven": true, "turn_proof_mark": mark}, 11)
	if tracker.State("agent") != Working {
		t.Fatal("a stale proof ended the reopened turn")
	}
}

func TestReplayedTurnBoundariesDoNotOvertakeNewerSameSecondHooks(t *testing.T) {
	tracker := &Tracker{}
	newer := map[string]any{"turn_id": "new", "hook_us": json.Number("10000002")}
	old := map[string]any{"turn_id": "old", "hook_us": json.Number("10000001")}
	tracker.Hook("agent", "UserPromptSubmit", newer, 10)
	tracker.Hook("agent", "UserPromptSubmit", old, 10)
	tracker.Hook("agent", "Stop", old, 10)
	tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": "old"}, 10)
	if tracker.State("agent") != Working {
		t.Fatal("a replayed older hook ended the current turn")
	}
	tracker.Hook("agent", "StopFailure", map[string]any{"inferred_turn": true, "turn_id": "new"}, 10)
	if tracker.State("agent") != Idle {
		t.Fatal("the current turn's failure did not end it")
	}
}

func TestOlderSameSecondSubagentStopStillClearsBackground(t *testing.T) {
	tracker := &Tracker{}
	tracker.Hook("agent", "Stop", map[string]any{"hook_us": json.Number("10000002"), "background_tasks": []any{map[string]any{"id": "child", "status": "running"}}}, 10)
	tracker.Hook("agent", "SubagentStop", map[string]any{"hook_us": json.Number("10000001"), "agent_id": "child"}, 10)
	if view := tracker.ViewOf("agent"); len(view.Background) != 0 || !view.BgKnown {
		t.Fatalf("background=%+v", view)
	}
}
