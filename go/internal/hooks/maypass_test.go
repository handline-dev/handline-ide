package hooks

import (
	"os"
	"path/filepath"
	"testing"
)

// failedCodexTurn has agent w, prompted on codex account cx, end its turn on the error info, read from its rollout.
func failedCodexTurn(t *testing.T, info string) *Recorder {
	t.Helper()
	h := testRecorder(t)
	rollout := filepath.Join(h.Home, "rollout.jsonl")
	line := `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":1000,"error":{"message":"the vendor's words","codex_error_info":` + info + `}}}`
	if err := os.WriteFile(rollout, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.FailedTurns = codexTurns{"cx": rollout}
	start := map[string]any{"session_id": "s1", "source": "startup", "transcript_path": rollout}
	if err := h.apply("w", "SessionStart", start, "s", 900); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p", 999); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec("UPDATE agent_state SET account = 'cx' WHERE agent = 'w'"); err != nil {
		t.Fatal(err)
	}
	if err := h.NoteFailedTurns(); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestATurnThatMayPassLeavesTheAgentRunning(t *testing.T) {
	h := failedCodexTurn(t, `"internal_server_error"`)
	if n := count(t, h.DB, "SELECT COUNT(*) FROM agent_state WHERE agent = 'w' AND state = 'RUNNING' AND stop_kind IS NULL"); n != 1 {
		t.Fatal("a passing error must leave the agent to the healer")
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'StopFailure' AND json_extract(payload, '$.error') = 'server_error'"); n != 1 {
		t.Fatal("the failed turn is not recorded")
	}
}
