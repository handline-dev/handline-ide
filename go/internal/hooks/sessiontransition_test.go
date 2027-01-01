package hooks

import (
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

func TestAProofBeforeCloseKeepsTheStopAndTheHook(t *testing.T) {
	for _, event := range []string{"SessionStart", "UserPromptSubmit", "Stop"} {
		t.Run(event, func(t *testing.T) {
			h := testRecorder(t)
			if err := sessionstate.Terminal(h.DB, "w", "%1", "/w"); err != nil {
				t.Fatal(err)
			}
			if _, _, err := sessionstate.Failed(h.DB, "w", sessionstate.Cause{Kind: verdict.StuckStuck, What: "stopped"}); err != nil {
				t.Fatal(err)
			}
			if err := sessionstate.Ended(h.DB, "w", "session", "closed"); err != nil {
				t.Fatal(err)
			}
			before, err := db.GetAgentState(h.DB, "w")
			if err != nil {
				t.Fatal(err)
			}
			if err := Apply(h.DB, h.Home, "w", event, map[string]any{}, "proof", before.ClosedAt.Int64-1); err != nil {
				t.Fatal(err)
			}
			after, err := db.GetAgentState(h.DB, "w")
			if err != nil || *after != *before {
				t.Fatalf("before=%+v after=%+v err=%v", before, after, err)
			}
			if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = ?", event) != 1 {
				t.Fatal("hook not recorded")
			}
		})
	}
}

func TestCurrentPromptEndsAStopAndStartsATurn(t *testing.T) {
	h := testRecorder(t)
	if _, _, err := sessionstate.Failed(h.DB, "w", sessionstate.Cause{Kind: verdict.StuckStuck, What: "stopped"}); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h.DB, h.Home, "w", "UserPromptSubmit", map[string]any{}, "proof", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(h.DB, "w")
	if err != nil || row.State != "RUNNING" || row.StopKind.Valid {
		t.Fatalf("row=%+v err=%v", row, err)
	}
	if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'stop_ended'") != 1 {
		t.Fatal("stop did not end once")
	}
}

func TestPromptDoesNotEndAHandoff(t *testing.T) {
	h := testRecorder(t)
	if _, _, err := sessionstate.Failed(h.DB, "w", sessionstate.Cause{Kind: verdict.StuckStuck, What: "stopped"}); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.HandoffStarted(h.DB, "w", "handoff"); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h.DB, h.Home, "w", "UserPromptSubmit", map[string]any{}, "proof", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	row, err := db.GetAgentState(h.DB, "w")
	if err != nil || row.State != "HANDOFF" {
		t.Fatalf("row=%+v err=%v", row, err)
	}
}
