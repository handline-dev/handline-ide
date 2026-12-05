package hooks

import (
	"testing"
	"time"
)

const creditsBody = `429 {"type":"error","error":{"type":"rate_limit_error","message":"Usage credits are required for this model.",` +
	`"details":{"error_code":"credits_required","can_user_purchase_credits":true}}}`

// A model refused for want of usage credits is no usage wall: the event keeps its error_code and no limit.
func TestACreditsRefusalIsKeptByItsCodeNotReadAsAWall(t *testing.T) {
	h := testRecorder(t)
	at := time.Now().Unix() - 10
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p", at); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "StopFailure", map[string]any{"error": "rate_limit", "error_details": creditsBody}, "f", at+1); err != nil {
		t.Fatal(err)
	}
	var detail string
	h.DB.QueryRow("SELECT detail FROM agent_state WHERE agent = 'w'").Scan(&detail)
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'StopFailure' AND json_extract(payload, '$.limit') IS NULL AND "+
		"json_extract(payload, '$.error_code') = 'credits_required'"); n != 1 || detail != "its turn ended on an error: its account has no usage credits for its model" {
		t.Fatalf("read as a wall: %d %q", n, detail)
	}
}

func TestOnlyTheCreditsCodeIsARefusal(t *testing.T) {
	cut := creditsBody[:150] + `"error_code":"credits_required"`
	for body, want := range map[string]bool{creditsBody: true, cut: true, "429 {\"type\":\"error\",\"error\":{\"type\":\"rate_limit_error\"}}": false, "": false} {
		if got := creditsRequired(map[string]any{"error": "rate_limit", "error_details": body}); got != want {
			t.Errorf("%q: %v", body, got)
		}
	}
	if creditsRequired(map[string]any{"error": "server_error", "error_details": creditsBody}) {
		t.Error("another error")
	}
}
