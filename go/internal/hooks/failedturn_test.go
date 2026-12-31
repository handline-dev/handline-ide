package hooks

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/codex"
)

// codexLimits is a TurnReader over codex's own, each codex account's session s1 kept at the path it maps to.
type codexTurns map[string]string

func (c codexTurns) Hookless(acct string) bool { return c[acct] != "" }
func (c codexTurns) Transcript(acct, session string) string {
	if session != "s1" {
		return ""
	}
	return c[acct]
}
func (codexTurns) FailedTurn(_, transcript string) (agent.FailedTurn, bool) {
	return codex.Account{}.FailedTurn(transcript)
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
	h.FailedTurns = codexTurns{"cx": rollout}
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
	const walls = "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'StopFailure' AND ts = ? AND json_extract(payload, '$.error') = 'rate_limit' " +
		"AND json_extract(payload, '$.limit') LIKE '%usage limit%'"
	for range 2 {
		if err := h.NoteFailedTurns(); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, h.DB, walls, ended); n != 1 {
		t.Fatalf("%d walls recorded, want 1", n)
	}
	// a day on, the applied id is gone: only the turn since keeps the wall from being recorded again
	if _, err := h.DB.Exec("DELETE FROM events WHERE kind = 'StopFailure'; DELETE FROM hook_applied WHERE request_id LIKE 'failed-turn:%'"); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute) // the transcript is written again, so it is read again
	if err := os.Chtimes(rollout, later, later); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p2", ended+5); err != nil {
		t.Fatal(err)
	}
	if err := h.NoteFailedTurns(); err != nil {
		t.Fatal(err)
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'StopFailure'"); n != 0 {
		t.Fatalf("a turn since, and the old wall recorded again: %d", n)
	}
}

// A runner has no board: it reads the transcript its forwarded session start named, and forwards the wall once, through the spool
// while the master is away.
func TestARunnerForwardsACodexTurnRefusedAtTheLimit(t *testing.T) {
	home := t.TempDir()
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(home, "rollout.jsonl")
	if err := os.WriteFile(rollout, b, 0o600); err != nil {
		t.Fatal(err)
	}
	type sent struct {
		kind, rid string
		data      map[string]any
		at        int64
	}
	var got []sent
	away := false
	h := &Recorder{Home: home, Log: func(string, ...any) {}, FailedTurns: codexTurns{}, Forward: func(_, kind string, data map[string]any, rid string, at int64) (string, error) {
		if away {
			return "", ErrUnreached
		}
		got = append(got, sent{kind, rid, data, at})
		return "", nil
	}}
	const ended = int64(1797207906)
	if err := h.apply("w", "SessionStart", map[string]any{"session_id": "s1", "transcript_path": rollout}, "s", ended-60); err != nil {
		t.Fatal(err)
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p1", ended); err != nil {
		t.Fatal(err)
	}
	away = true
	for range 2 {
		if err := h.NoteFailedTurns(); err != nil {
			t.Fatal(err)
		}
	}
	if len(got) != 2 {
		t.Fatalf("sent while the master is away: %v", got)
	}
	away = false
	if _, err := h.Ingest(); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute) // the transcript is written again, so it is read again
	if err := os.Chtimes(rollout, later, later); err != nil {
		t.Fatal(err)
	}
	if err := h.NoteFailedTurns(); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("want the wall sent once, got %v", got)
	}
	w := got[2]
	if w.kind != "StopFailure" || w.at != ended || w.data["error"] != "rate_limit" || w.data["session_id"] != "s1" ||
		w.rid != failedTurnPrefix+"01a271f0-5970-7ec2-9593-688af204d2d5" {
		t.Fatalf("the wall forwarded as %+v", w)
	}
}

// A session that outlived the runner's restart sent no session start since: its prompt names the transcript. A prompt after the wall
// keeps it from being sent.
func TestARunnerReadsTheTranscriptAnyEventNames(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const ended = int64(1797207906)
	for after, want := range map[int64]int{ended: 1, ended + 1: 0} {
		home := t.TempDir()
		rollout := filepath.Join(home, "rollout.jsonl")
		if err := os.WriteFile(rollout, b, 0o600); err != nil {
			t.Fatal(err)
		}
		walls := 0
		h := &Recorder{Home: home, Log: func(string, ...any) {}, FailedTurns: codexTurns{}, Forward: func(_, kind string, _ map[string]any, _ string, _ int64) (string, error) {
			if kind == "StopFailure" {
				walls++
			}
			return "", nil
		}}
		if err := h.apply("w", "UserPromptSubmit", map[string]any{"session_id": "s1", "transcript_path": rollout}, "p1", after); err != nil {
			t.Fatal(err)
		}
		if err := h.NoteFailedTurns(); err != nil {
			t.Fatal(err)
		}
		if walls != want {
			t.Errorf("a prompt at %d: %d walls sent, want %d", after-ended, walls, want)
		}
	}
}
