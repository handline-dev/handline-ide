package hooks

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
)

// codexLimits is a LimitReader over codex's own, each codex account's session s1 kept at the path it maps to.
type codexLimits map[string]string

func (c codexLimits) Hookless(acct string) bool { return c[acct] != "" }
func (c codexLimits) Transcript(acct, session string) string {
	if session != "s1" {
		return ""
	}
	return c[acct]
}
func (codexLimits) LimitStop(_, transcript string) (agent.LimitStop, bool) {
	return codex.Account{}.LimitStop(transcript)
}

// A codex turn refused at the limit fires no hook: its StopFailure is read from the transcript the session's start named, recorded once
// as a wall, and not again once the agent has run a turn since.
func TestACodexTurnRefusedAtTheLimitIsRecordedAsTheWall(t *testing.T) {
	h := testRecorder(t)
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(h.Home, "rollout.jsonl")
	if err := os.WriteFile(rollout, b, 0o600); err != nil {
		t.Fatal(err)
	}
	h.Limits = codexLimits{"cx": rollout}
	const ended = int64(1797207906)
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p0", ended-100); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec("UPDATE agent_state SET account = 'cx' WHERE agent = 'w'"); err != nil {
		t.Fatal(err)
	}
	start := map[string]any{"session_id": "s1", "source": "startup", "transcript_path": rollout}
	if err := h.apply("w", "SessionStart", start, "s", ended-60); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p1", ended); err != nil {
		t.Fatal(err)
	}
	walls := "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'StopFailure' AND ts = ? AND json_extract(payload, '$.error') = 'rate_limit' " +
		"AND json_extract(payload, '$.limit') LIKE '%usage limit%'"
	for range 2 {
		if err := h.NoteLimitStops(); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, h.DB, walls, ended); n != 1 {
		t.Fatalf("%d walls recorded, want 1", n)
	}
	// a day on, the applied id is gone: only the turn since keeps the wall from being recorded again
	if _, err := h.DB.Exec("DELETE FROM events WHERE kind = 'StopFailure'; DELETE FROM hook_applied WHERE request_id LIKE 'limit-stop:%'"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute) // the transcript is written again, so it is read again
	if err := os.Chtimes(rollout, later, later); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p2", ended+5); err != nil {
		t.Fatal(err)
	}
	if err := h.NoteLimitStops(); err != nil {
		t.Fatal(err)
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'StopFailure'"); n != 0 {
		t.Fatalf("a turn since, and the old wall recorded again: %d", n)
	}
}
