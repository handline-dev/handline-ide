package hooks

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/protocol/rpc"
)

// transcriptTurns is a TurnReader over made-up transcripts: each one's failed turn, by path.
type transcriptTurns map[string]agent.FailedTurn

func (transcriptTurns) Hookless(string) bool                { return true }
func (transcriptTurns) Transcript(_, session string) string { return session }
func (r transcriptTurns) FailedTurn(_, transcript string) (agent.FailedTurn, bool) {
	turn, ok := r[transcript]
	return turn, ok
}

type forwardedFailure struct{ launch, turn string }

// runnerRecorder is a runner's recorder whose agent w has launch "old" prepared, and the failures it forwarded.
func runnerRecorder(t *testing.T, reader transcriptTurns) (*Recorder, *[]forwardedFailure) {
	t.Helper()
	sent := &[]forwardedFailure{}
	h := &Recorder{Home: t.TempDir(), Log: t.Logf, Turns: &turns.Tracker{}, FailedTurns: reader}
	h.Forward = func(_, kind string, data map[string]any, _ string, _ int64) (string, error) {
		if kind == "StopFailure" {
			launch, _ := data["handline_launch"].(string)
			turn, _ := data["turn_id"].(string)
			*sent = append(*sent, forwardedFailure{launch, turn})
		}
		return "", nil
	}
	h.Turns.Prepared("w", "old")
	return h, sent
}

func hearHook(t *testing.T, h *Recorder, kind, launch, transcript, turn string, at int64) {
	t.Helper()
	data := map[string]any{"session_id": transcript, "transcript_path": transcript, "turn_id": turn}
	if launch != "" {
		data["handline_launch"] = launch
	}
	id := fmt.Sprint(kind, launch, turn, at)
	if _, err := h.Record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": kind, "data": data, "request_id": id, "at": json.Number(strconv.FormatInt(at, 10))}); err != nil {
		t.Error(err)
	}
}

func writeTranscript(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func scan(t *testing.T, h *Recorder) {
	t.Helper()
	if err := h.NoteFailedTurns(); err != nil {
		t.Fatal(err)
	}
}

func TestALateHookOfTheOldLaunchKeepsTheCurrentFailure(t *testing.T) {
	for _, late := range []string{"Stop", "StopFailure"} {
		for _, resumed := range []bool{false, true} {
			t.Run(fmt.Sprint(late, " resumed=", resumed), func(t *testing.T) {
				dir, reader := t.TempDir(), transcriptTurns{}
				before, now := filepath.Join(dir, "old"), filepath.Join(dir, "new")
				if resumed {
					now = before
				}
				h, sent := runnerRecorder(t, reader)
				hearHook(t, h, "UserPromptSubmit", "old", before, "one", 100)
				h.Turns.Prepared("w", "new")
				hearHook(t, h, "UserPromptSubmit", "new", now, "two", 110)
				hearHook(t, h, late, "old", before, "one", 105)
				reader[now] = agent.FailedTurn{TurnID: "two", At: 112, Error: "rate_limit"}
				writeTranscript(t, now, "failed")
				scan(t, h)
				scan(t, h)
				var got []forwardedFailure
				for _, f := range *sent {
					if f.turn == "two" {
						got = append(got, f)
					}
				}
				if len(got) != 1 || got[0].launch != "new" {
					t.Fatalf("the current failure was forwarded as %v", got)
				}
			})
		}
	}
}

// The old launch's failure is not sent again as the new launch's when the same transcript is written on.
func TestAnOldFailureIsSentOnceAcrossAResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rollout")
	reader := transcriptTurns{path: {TurnID: "one", At: 105, Error: "rate_limit"}}
	h, sent := runnerRecorder(t, reader)
	hearHook(t, h, "UserPromptSubmit", "old", path, "one", 100)
	h.Turns.Prepared("w", "new") // before the scan: the old failure is heard once it is no longer current
	writeTranscript(t, path, "failed")
	scan(t, h)
	writeTranscript(t, path, "failed, resumed")
	scan(t, h)
	hearHook(t, h, "UserPromptSubmit", "new", path, "two", 110)
	writeTranscript(t, path, "failed, resumed, prompted")
	scan(t, h)
	if len(*sent) != 1 || (*sent)[0] != (forwardedFailure{"old", "one"}) {
		t.Fatalf("forwarded %v, want the old failure once", *sent)
	}
}

func TestWithoutAPreparedLaunchTheNewestHookNamesTheSession(t *testing.T) {
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "second")
	h, _ := runnerRecorder(t, transcriptTurns{})
	h.Turns.Prepared("w", "")
	hearHook(t, h, "UserPromptSubmit", "a", first, "one", 100)
	hearHook(t, h, "UserPromptSubmit", "b", second, "two", 101)
	if got := h.hosted.starts(); len(got) != 1 || got[0].transcript != second || got[0].launch != "b" {
		t.Fatalf("session named by %+v", got)
	}
}

// A hook being heard holds heardMu until its session is noted, so a hook of a launch prepared meanwhile is noted after it.
func TestAHookHeardWhileALaunchIsPreparedCannotOutlastTheNewOne(t *testing.T) {
	dir := t.TempDir()
	before, now := filepath.Join(dir, "old"), filepath.Join(dir, "new")
	h, _ := runnerRecorder(t, transcriptTurns{})
	inside, release := make(chan struct{}), make(chan struct{})
	first := true
	h.Turns.OnChange(func(string) { // called inside hearLocked, before the session is noted
		if first {
			first = false
			close(inside)
			<-release
		}
	})
	oldDone, newDone := make(chan struct{}), make(chan struct{})
	go func() { defer close(oldDone); hearHook(t, h, "UserPromptSubmit", "old", before, "one", 100) }()
	<-inside
	h.Turns.Prepared("w", "new")
	go func() { defer close(newDone); hearHook(t, h, "UserPromptSubmit", "new", now, "two", 110) }()
	select {
	case <-newDone:
		t.Error("the new hook was heard while the old one was")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-oldDone
	<-newDone
	if got := h.hosted.starts(); len(got) != 1 || got[0].transcript != now || got[0].launch != "new" {
		t.Fatalf("session named by %+v", got)
	}
}

func TestTheBoardReadsTheCurrentLaunchesTranscript(t *testing.T) {
	for _, prepared := range []string{"new", ""} {
		for _, resumed := range []bool{false, true} {
			t.Run(fmt.Sprintf("prepared=%q resumed=%v", prepared, resumed), func(t *testing.T) {
				h, dir, reader := testRecorder(t), t.TempDir(), transcriptTurns{}
				h.FailedTurns = reader
				before, now := filepath.Join(dir, "old"), filepath.Join(dir, "new")
				if resumed {
					now = before
				}
				at := time.Now().Unix() - 20
				hook := func(kind, launch, session, turn string, at int64) {
					t.Helper()
					if err := h.apply("w", kind, map[string]any{"session_id": session, "turn_id": turn, "handline_launch": launch}, fmt.Sprint(kind, launch), at); err != nil {
						t.Fatal(err)
					}
				}
				hook("UserPromptSubmit", "old", before, "one", at)
				if _, err := h.DB.Exec("UPDATE agent_state SET account='cx' WHERE agent='w'"); err != nil {
					t.Fatal(err)
				}
				payload, _ := json.Marshal(map[string]any{"launch": prepared})
				if _, err := h.DB.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(?,'w','session_prepared',?)", at+1, string(payload)); err != nil {
					t.Fatal(err)
				}
				hook("UserPromptSubmit", "new", now, "two", at+2)
				wantPath, wantLaunch := now, "new"
				hook("Stop", "old", before, "one", at+1)
				if prepared == "" { // the newest hook names the session, as before launches had identities
					wantPath, wantLaunch = before, "old"
				}
				reader[wantPath] = agent.FailedTurn{TurnID: "two", At: at + 5, Error: "rate_limit"}
				writeTranscript(t, wantPath, "failed")
				scan(t, h)
				scan(t, h)
				if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure' AND json_extract(payload,'$.handline_launch')=?", wantLaunch); n != 1 {
					t.Fatalf("%d failures with launch %s, want 1", n, wantLaunch)
				}
				if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind='StopFailure'"); n != 1 {
					t.Fatalf("%d failures recorded, want 1", n)
				}
			})
		}
	}
}
