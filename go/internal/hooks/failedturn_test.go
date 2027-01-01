package hooks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestInferredFailureNeedsTheLatestPromptAndIsRecordedOnce(t *testing.T) {
	for _, test := range []struct {
		name, promptID string
		stamp          int64
		want           bool
	}{
		{"matching", "turn", 10, true}, {"different", "new", 10, false},
		{"old prompt before", "", 9, true}, {"old prompt same second", "", 10, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			h := testRecorder(t)
			payload, _ := json.Marshal(map[string]any{"session_id": "s", "turn_id": test.promptID})
			if _, err := h.DB.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(?,'w','UserPromptSubmit',?)", test.stamp, string(payload)); err != nil {
				t.Fatal(err)
			}
			got, err := db.MatchingFailedTurnPrompt(h.DB, "w", "s", "turn", 10)
			if err != nil || got != test.want {
				t.Fatalf("matching=%v err=%v", got, err)
			}
		})
	}
	h := testRecorder(t)
	if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'w','StopFailure','{"turn_id":"first"}')`); err != nil {
		t.Fatal(err)
	}
	if seen, err := db.FailureRecorded(h.DB, "w", 10, "first"); err != nil || !seen {
		t.Fatalf("same failure=%v err=%v", seen, err)
	}
	if seen, err := db.FailureRecorded(h.DB, "w", 10, "second"); err != nil || seen {
		t.Fatalf("second failure=%v err=%v", seen, err)
	}
}

func TestTwoInferredFailuresInOneSecondCannotEndEachOthersTurn(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{}
	h.Turns.Prepared("w", "launch")
	at := time.Now().Unix() - 1
	h.Turns.Hook("w", "UserPromptSubmit", map[string]any{"handline_launch": "launch", "turn_id": "second"}, at)
	for _, id := range []string{"first", "second"} {
		seen, err := db.FailureRecorded(h.DB, "w", at, id)
		if err != nil || seen {
			t.Fatalf("%s already seen=%v err=%v", id, seen, err)
		}
		turn := agent.FailedTurn{TurnID: id, At: at, Error: "rate_limit"}
		if err := h.apply("w", "StopFailure", failedTurnEvent("s", "rollout", "", turn), failedTurnPrefix+id, at); err != nil {
			t.Fatal(err)
		}
		want := turns.Working
		if id == "second" {
			want = turns.Idle
		}
		if got := h.Turns.State("w"); got != want {
			t.Fatalf("%s changed turn to %v", id, got)
		}
	}
	if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent='w' AND kind='StopFailure'") != 2 {
		t.Fatal("both failures were not recorded")
	}
}

func TestReplayedPromptCannotMakeAnOldFailureEndTheCurrentTurn(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{}
	at := time.Now().Unix() - 1
	prompt := func(id, stamp string) {
		t.Helper()
		raw := map[string]any{"session_id": "s", "turn_id": id, "hook_us": json.Number(stamp)}
		if err := h.apply("w", "UserPromptSubmit", raw, "prompt-"+id, at); err != nil {
			t.Fatal(err)
		}
	}
	base := at * 1_000_000
	prompt("new", strconv.FormatInt(base+2, 10))
	prompt("old", strconv.FormatInt(base+1, 10))
	for _, id := range []string{"old", "new"} {
		failure := failedTurnEvent("s", "rollout", "", agent.FailedTurn{TurnID: id, At: at, Error: "rate_limit"})
		if err := h.apply("w", "StopFailure", failure, "failure-"+id, at); err != nil {
			t.Fatal(err)
		}
		wantState, wantTurn := "RUNNING", turns.Working
		if id == "new" {
			wantState, wantTurn = "IDLE", turns.Idle
		}
		var state string
		if err := h.DB.QueryRow("SELECT state FROM agent_state WHERE agent = 'w'").Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state != wantState || h.Turns.State("w") != wantTurn {
			t.Fatalf("%s: board=%s tracker=%v", id, state, h.Turns.State("w"))
		}
	}
	if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure'") != 2 {
		t.Fatal("both failures must be recorded")
	}
}

type mutableFailedTurn struct {
	path string
	turn agent.FailedTurn
}

func (*mutableFailedTurn) Hookless(string) bool            { return true }
func (r *mutableFailedTurn) Transcript(_, _ string) string { return r.path }
func (r *mutableFailedTurn) FailedTurn(_, _ string) (agent.FailedTurn, bool) {
	return r.turn, true
}

func TestReplayedPromptAndFailureAfterRestart(t *testing.T) {
	for _, forwarded := range []bool{false, true} {
		t.Run(strconv.FormatBool(forwarded), func(t *testing.T) {
			h := testRecorder(t)
			at := time.Now().Unix() - 1
			stamp := at * 1_000_000
			if _, err := db.AddEventAt(h.DB, at-1, "w", "SessionStart", db.KV{K: "session_id", V: "s"}); err != nil {
				t.Fatal(err)
			}
			prompt := func(id string, offset int64) map[string]any {
				return map[string]any{"session_id": "s", "turn_id": id, "hook_us": json.Number(strconv.FormatInt(stamp+offset, 10))}
			}
			if err := h.apply("w", "UserPromptSubmit", prompt("new", 2), "new-prompt", at); err != nil {
				t.Fatal(err)
			}
			if _, err := h.DB.Exec("UPDATE agent_state SET account='cx' WHERE agent='w'"); err != nil {
				t.Fatal(err)
			}
			if err := AppendSpool(h.Home, "w", "UserPromptSubmit", prompt("old", 1), "old-prompt", at); err != nil {
				t.Fatal(err)
			}
			if _, err := h.Ingest(); err != nil {
				t.Fatal(err)
			}
			h.Turns = &turns.Tracker{}
			path := filepath.Join(h.Home, "rollout")
			reader := &mutableFailedTurn{path: path}
			h.FailedTurns = reader
			for _, id := range []string{"old", "new"} {
				reader.turn = agent.FailedTurn{TurnID: id, At: at, Error: "rate_limit", Why: "usage limit"}
				if forwarded {
					_, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "StopFailure", "data": failedTurnEvent("s", path, "", reader.turn), "request_id": "failure-" + id, "at": json.Number(strconv.FormatInt(at, 10))})
					if err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.WriteFile(path, []byte(id), 0o600); err != nil {
						t.Fatal(err)
					}
					if err := h.NoteFailedTurns(); err != nil {
						t.Fatal(err)
					}
				}
				wantState, wantTurn := "RUNNING", turns.Unknown
				if id == "new" {
					wantState = "IDLE"
					wantTurn = turns.Idle
				}
				var state string
				if err := h.DB.QueryRow("SELECT state FROM agent_state WHERE agent='w'").Scan(&state); err != nil {
					t.Fatal(err)
				}
				if state != wantState || h.Turns.State("w") != wantTurn {
					t.Fatalf("%s: board=%s tracker=%v", id, state, h.Turns.State("w"))
				}
			}
			if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure' AND json_extract(payload,'$.error')='rate_limit'") != 2 {
				t.Fatal("both limits must be recorded")
			}
		})
	}
}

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

type sessionProbe struct{ sessions []string }

func (*sessionProbe) Hookless(string) bool { return true }
func (p *sessionProbe) Transcript(_, session string) string {
	p.sessions = append(p.sessions, session)
	return ""
}
func (*sessionProbe) FailedTurn(_, _ string) (agent.FailedTurn, bool) {
	return agent.FailedTurn{}, false
}

func TestFailedTurnScannerUsesTheCurrentLaunchSession(t *testing.T) {
	for _, replay := range []bool{false, true} {
		t.Run(map[bool]string{false: "start before launching", true: "old start replayed"}[replay], func(t *testing.T) {
			h := testRecorder(t)
			if err := h.apply("w", "UserPromptSubmit", map[string]any{"session_id": "old"}, "initial", 1); err != nil {
				t.Fatal(err)
			}
			if _, err := h.DB.Exec("UPDATE agent_state SET account='cx' WHERE agent='w'"); err != nil {
				t.Fatal(err)
			}
			if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(2,'w','session_prepared','{"launch":"new"}'),(3,'w','SessionStart','{"handline_launch":"new","session_id":"new"}')`); err != nil {
				t.Fatal(err)
			}
			if replay {
				if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(4,'w','SessionStart','{"handline_launch":"old","session_id":"old"}')`); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(4,'w','launching','{}')`); err != nil {
					t.Fatal(err)
				}
			}
			probe := &sessionProbe{}
			h.FailedTurns = probe
			if err := h.NoteFailedTurns(); err != nil {
				t.Fatal(err)
			}
			if len(probe.sessions) != 1 || probe.sessions[0] != "new" {
				t.Fatalf("sessions %v", probe.sessions)
			}
		})
	}
}

func TestFailedTurnWaitsForItsLaunchStart(t *testing.T) {
	h := testRecorder(t)
	rollout, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.Home, "rollout.jsonl")
	if err := os.WriteFile(path, rollout, 0o600); err != nil {
		t.Fatal(err)
	}
	h.FailedTurns = codexTurns{"cx": path}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{"session_id": "old"}, "initial", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec("UPDATE agent_state SET account='cx' WHERE agent='w'"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(2,'w','session_prepared','{"launch":"new","resumes":"s1"}'),(3,'w','SessionStart','{"handline_launch":"old","session_id":"old"}')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.NoteFailedTurns(); err != nil {
			t.Fatal(err)
		}
	}
	if got := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure'"); got != 0 {
		t.Fatalf("before start: %d failures", got)
	}
	if _, err := h.DB.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'w','SessionStart','{"handline_launch":"new","session_id":"s1"}')`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := h.NoteFailedTurns(); err != nil {
			t.Fatal(err)
		}
	}
	if got := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure'"); got != 1 {
		t.Fatalf("after start: %d failures", got)
	}
	if got := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure' AND json_extract(payload,'$.handline_launch')='new'"); got != 1 {
		t.Fatalf("after start: %d failures carry the launch", got)
	}
}

// A codex turn refused at the limit fires no hook: its StopFailure is read from the transcript the session's start named, recorded once
// as a wall. A late wall is still recorded after the agent has started another turn.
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
	start := map[string]any{"session_id": "s1", "source": "startup", "transcript_path": rollout, "handline_launch": "launch"}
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
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'StopFailure' AND json_extract(payload, '$.handline_launch') = 'launch'"); n != 1 {
		t.Fatalf("%d inferred failures kept the launch", n)
	}
	// If the old record was removed, a later prompt does not prevent recording the wall again.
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
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'StopFailure'"); n != 1 {
		t.Fatalf("a late wall was not recorded: %d", n)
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
	if _, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "SessionStart", "data": map[string]any{"session_id": "s1", "transcript_path": rollout, "handline_launch": "launch"}, "request_id": "s", "at": json.Number(strconv.FormatInt(ended-60, 10))}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "UserPromptSubmit", "data": map[string]any{}, "request_id": "p1", "at": json.Number(strconv.FormatInt(ended, 10))}); err != nil {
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
	if w.kind != "StopFailure" || w.at != ended || w.data["error"] != "rate_limit" || w.data["session_id"] != "s1" || w.data["handline_launch"] != "launch" ||
		w.rid != failedTurnPrefix+"01a271f0-5970-7ec2-9593-688af204d2d5" {
		t.Fatalf("the wall forwarded as %+v", w)
	}
}

// A session that outlived the runner's restart names its transcript in its prompt. The failure still goes to the board even if a
// later prompt means it must not end the current turn.
func TestARunnerReadsTheTranscriptAnyEventNames(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-wall.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const ended = int64(1797207906)
	for after, want := range map[int64]int{ended: 1, ended + 1: 1} {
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
		if _, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "UserPromptSubmit", "data": map[string]any{"session_id": "s1", "transcript_path": rollout}, "request_id": "p1", "at": json.Number(strconv.FormatInt(after, 10))}); err != nil {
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
