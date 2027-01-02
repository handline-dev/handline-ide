package hooks

import (
	"database/sql"
	"encoding/json"
	"github.com/handline/handline/go/agentctl/verdict"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/fresheyes"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func testRecorder(t *testing.T) *Recorder {
	t.Helper()
	home := t.TempDir()
	db, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &Recorder{DB: db, Home: home, Log: func(string, ...any) {}}
}

func TestStoredStopIsInvalidatedByTheAgentsOwnLaterTool(t *testing.T) {
	for _, subagent := range []bool{false, true} {
		t.Run(strconv.FormatBool(subagent), func(t *testing.T) {
			h := testRecorder(t)
			at := time.Now().Unix() - 1
			stamp := at * 1_000_000
			apply := func(kind, id string, offset int64, raw map[string]any) {
				t.Helper()
				raw["session_id"] = "s"
				raw["hook_us"] = json.Number(strconv.FormatInt(stamp+offset, 10))
				if err := Apply(h.DB, h.Home, "w", kind, raw, id, at); err != nil {
					t.Fatal(err)
				}
			}
			apply("PostToolUse", "before", 1, map[string]any{})
			apply("Stop", "stop", 2, map[string]any{"background_tasks": []any{}})
			if _, known, err := db.StopBackground(h.DB, "w", "s"); err != nil || !known {
				t.Fatalf("before Stop: known=%v err=%v", known, err)
			}
			raw := map[string]any{}
			if subagent {
				raw["agent_id"] = "child"
			}
			apply("PostToolUse", "after", 3, raw)
			if _, known, err := db.StopBackground(h.DB, "w", "s"); err != nil || known != subagent {
				t.Fatalf("after Stop: known=%v err=%v", known, err)
			}
		})
	}
}

func TestAnOldLocalHookIsRecordedButCannotChangeAPreparedTurn(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{}
	h.Turns.Prepared("w", "new")
	at := time.Now().Unix()
	if err := h.apply("w", "Stop", map[string]any{"handline_launch": "old", "session_id": "s"}, "old-stop", at); err != nil {
		t.Fatal(err)
	}
	if h.Turns.State("w") != turns.Unknown {
		t.Fatal("an old local Stop changed the prepared turn")
	}
	if count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent='w' AND kind='Stop'") != 1 {
		t.Fatal("the old hook was not recorded")
	}
	if err := h.apply("w", "UserPromptSubmit", map[string]any{"handline_launch": "new", "session_id": "s"}, "new-prompt", at); err != nil {
		t.Fatal(err)
	}
	if h.Turns.State("w") != turns.Working {
		t.Fatal("the current launch's prompt was refused")
	}
}

func count(t *testing.T, db *sql.DB, q sqltext.SQL, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRow(string(q), args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAHookAppliesOnceByRequestIDAndALateOneMovesNothing(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	apply := func(kind, rid string, at int64) {
		t.Helper()
		if err := Apply(h.DB, h.Home, "w", kind, map[string]any{}, rid, at); err != nil {
			t.Fatal(err)
		}
	}
	apply("UserPromptSubmit", "a", now-10)
	apply("UserPromptSubmit", "a", now-9) // the same id
	apply("Stop", "b", now-5)             // RUNNING -> IDLE
	apply("UserPromptSubmit", "c", now-8) // late: recorded, nothing moves
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w'"); n != 3 {
		t.Errorf("%d events, want 3", n)
	}
	var state string
	h.DB.QueryRow("SELECT state FROM agent_state WHERE agent = 'w'").Scan(&state)
	if state != "IDLE" {
		t.Errorf("state %s: a late event moved it", state)
	}
}

func TestOnlyAFreshSessionStartNamesTheLaunchItCameFrom(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	start := func(source, sid string) {
		t.Helper()
		if err := Apply(h.DB, h.Home, "w", "SessionStart", map[string]any{"source": source, "session_id": sid}, sid, now); err != nil {
			t.Fatal(err)
		}
	}
	named := func() string {
		var sid sql.NullString
		h.DB.QueryRow("SELECT session_id FROM session_starts WHERE agent = 'w' ORDER BY id LIMIT 1").Scan(&sid)
		return sid.String
	}
	if _, err := h.DB.Exec("INSERT INTO p_7031.session_starts (agent, ts, cause, resumed, text, prompt) VALUES ('w', ?, 'wake', 0, '', '')", now); err != nil {
		t.Fatal(err)
	}
	start("clear", "s-clear")
	if got := named(); got != "" {
		t.Errorf("a /clear claimed the launch: %q", got)
	}
	start("startup", "s-new")
	if got := named(); got != "s-new" {
		t.Errorf("the new session did not name its launch: %q", got)
	}
	if _, err := h.DB.Exec("INSERT INTO p_7031.session_starts (agent, ts, cause, resumed, text, prompt) VALUES ('w', ?, 'launch', 0, '', '')", now-7200); err != nil {
		t.Fatal(err)
	}
	start("startup", "s-late")
	if n := count(t, h.DB, "SELECT COUNT(*) FROM session_starts WHERE session_id = 's-late'"); n != 0 {
		t.Errorf("a launch too old was claimed")
	}
}

func TestTaggedLateStartBindsOnlyItsOwnLaunch(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	if _, err := h.DB.Exec("INSERT INTO p_7031.session_starts (agent,ts,cause,resumed,text,prompt,launch) VALUES ('w',?,'wake',0,'','','old-launch'),('w',?,'wake',0,'','','new-launch')", now-1000, now); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h.DB, h.Home, "w", "UserPromptSubmit", map[string]any{}, "latest", now); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h.DB, h.Home, "w", "SessionStart", map[string]any{"source": "startup", "session_id": "old-session", "handline_launch": "old-launch"}, "old", now-5); err != nil {
		t.Fatal(err)
	}
	var old, current sql.NullString
	if err := h.DB.QueryRow("SELECT session_id FROM session_starts WHERE launch='old-launch'").Scan(&old); err != nil {
		t.Fatal(err)
	}
	if err := h.DB.QueryRow("SELECT session_id FROM session_starts WHERE launch='new-launch'").Scan(&current); err != nil {
		t.Fatal(err)
	}
	if old.String != "old-session" || current.Valid {
		t.Fatalf("old=%v new=%v", old, current)
	}
}

func TestATaggedStartupNamesTheSessionItsRequestWasToldTo(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	if _, err := h.DB.Exec("INSERT INTO agent_state(agent,state,updated) VALUES('w','IDLE',?)", now); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCursor(h.DB, "notify:w", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AddEvent(h.DB, "w", db.SessionPreparedKind, db.KV{K: "launch", V: "launch"}); err != nil {
		t.Fatal(err)
	}
	if err := Apply(h.DB, h.Home, "w", "SessionStart", map[string]any{"source": "startup", "session_id": "s1", "handline_launch": "launch"}, "s1", now); err != nil {
		t.Fatal(err)
	}
	if got, err := db.NotifiedSession(h.DB, "w"); err != nil || got != "s1" {
		t.Fatalf("notified %q %v", got, err)
	}
}

func TestTheSpoolSetsABadLineAsideAndAppliesTheRest(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	good := `{"agent": "w", "kind": "Stop", "at": ` + itoa(now-5) + `, "data": {}, "request_id": "g1"}`
	os.WriteFile(spoolPath(h.Home), []byte("garbage\n"+good+"\n"+good+"\n"), 0o600)
	n, err := h.Ingest()
	if err != nil || n != 2 {
		t.Fatalf("applied %d, %v", n, err)
	}
	if c := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w'"); c != 1 {
		t.Errorf("%d events, want 1: a duplicate id applies once", c)
	}
	rej, _ := os.ReadFile(filepath.Join(h.Home, rejectedName))
	if !strings.Contains(string(rej), "garbage") {
		t.Errorf("rejected: %s", rej)
	}
	if _, err := os.Stat(ingesting(h.Home)); err == nil {
		t.Error("the ingest file was not removed")
	}
}

func TestAnIngestThatFailsKeepsTheLinesItDidNotApply(t *testing.T) {
	h := testRecorder(t)
	line := func(id string) string {
		return `{"agent": "w", "kind": "Stop", "at": 1, "data": {}, "request_id": "` + id + `"}`
	}
	os.WriteFile(ingesting(h.Home), []byte(line("k1")+"\n"+line("k2")+"\n"), 0o600)
	h.DB.Close() // every apply now fails: not the lines' fault
	if _, err := h.Ingest(); err == nil {
		t.Fatal("no error from a closed database")
	}
	b, _ := os.ReadFile(ingesting(h.Home))
	if !strings.Contains(string(b), "k1") || !strings.Contains(string(b), "k2") {
		t.Errorf("lines were lost: %s", b)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestAnUnansweredPermissionPromptIsNotedUntilTheAgentMovesOn(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	rid := 0
	apply := func(kind string, raw map[string]any) {
		t.Helper()
		rid++
		if err := Apply(h.DB, h.Home, "w", kind, raw, strconv.Itoa(rid), now); err != nil {
			t.Fatal(err)
		}
	}
	prompt := map[string]any{"notification_type": "permission_prompt", "message": "Claude needs your permission"}
	apply("Notification", map[string]any{"notification_type": "idle_prompt"})
	if _, ok := Notified(h.Home, "w"); ok {
		t.Fatal("an idle notification is no prompt")
	}
	for _, next := range []string{"PostToolUse", "PostToolUseFailure", "Stop", "StopFailure", "UserPromptSubmit", "SessionEnd"} {
		apply("Notification", prompt)
		if since, ok := Notified(h.Home, "w"); !ok || since != now {
			t.Fatalf("a permission prompt left unanswered is noted: %d %v", since, ok)
		}
		apply(next, map[string]any{"tool_name": "Bash"})
		if _, ok := Notified(h.Home, "w"); ok {
			t.Errorf("%s: the agent moved on, and the prompt is still noted", next)
		}
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'Notification' AND payload LIKE '%permission_prompt%'"); n != 6 {
		t.Errorf("%d permission_prompt events recorded, want 6", n)
	}
}

func TestTheViewIsToldWhenAHookRaisesOrClearsTheNeedsYouCard(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{Agent: func(string) string { return "w" }}
	var told int
	h.Turns.OnChange(func(string) { told++ })
	now := time.Now().Unix()
	apply := func(kind, rid string, raw map[string]any, want int) {
		t.Helper()
		told = 0
		if err := h.apply("w", kind, raw, rid, now); err != nil {
			t.Fatal(err)
		}
		if told != want {
			t.Errorf("%s: the view was told %d times, want %d", kind, told, want)
		}
	}
	apply("UserPromptSubmit", "a", map[string]any{}, 1)
	apply("Notification", "b", map[string]any{"notification_type": "permission_prompt"}, 1)
	apply("PostToolUse", "c", map[string]any{"tool_name": "Bash"}, 1)
	apply("PostToolUse", "d", map[string]any{"tool_name": "Bash"}, 0)
}

func TestAnInterruptIsWhatAStopWouldHaveDone(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{Agent: func(string) string { return "w" }}
	now := time.Now().Unix()
	if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "a", now); err != nil {
		t.Fatal(err)
	}
	if idle, known := h.Turns.WaitIdle("%1", 0); idle || !known {
		t.Fatalf("the tracker was not told the prompt: idle=%v known=%v", idle, known)
	}
	noteWait(h.Home, "w", "Bash", map[string]any{"command": "ls"}, 1)
	if err := MarkInterrupted(h.DB, h.Home, "w"); err != nil {
		t.Fatal(err)
	}
	var state, detail string
	h.DB.QueryRow("SELECT state, detail FROM agent_state WHERE agent = 'w'").Scan(&state, &detail)
	if state != "IDLE" || detail != "interrupted its turn" || ReadWait(h.Home, "w") != nil {
		t.Fatalf("%s %q, wait %v", state, detail, ReadWait(h.Home, "w"))
	}
	h.DB.Exec("UPDATE agent_state SET state = 'STALLED' WHERE agent = 'w'")
	if err := MarkInterrupted(h.DB, h.Home, "w"); err != nil {
		t.Fatal(err)
	}
	h.DB.QueryRow("SELECT state FROM agent_state WHERE agent = 'w'").Scan(&state)
	if state != "STALLED" {
		t.Fatalf("an interrupt moved a state the daemon owns: %s", state)
	}
}

// The call that ran (or failed) after its permission question was answered at the agent's own dialog closes that question; a parallel
// call to another tool or command leaves it open.
func TestAToolCallThatRanClosesItsPermissionQuestion(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	open := func() int {
		return count(t, h.DB, "SELECT COUNT(*) FROM prompt_blocks WHERE agent = 'w' AND gone_at IS NULL")
	}
	for i, c := range []struct {
		event, tool, command string
		closes               bool
	}{
		{"PostToolUse", "Bash", "other", false},
		{"PostToolUse", "Read", "cd /x && make", false},
		{"PostToolUse", "Bash", "cd /x && make", true},
		{"PostToolUseFailure", "Bash", "cd /x && make", true},
	} {
		if _, err := h.DB.Exec("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen) "+
			"VALUES('w','permission',?, 't','[]', ?, 1, ?, ?)", "fp"+strconv.Itoa(i),
			`{"source":"hook","tool":"Bash","command":"cd /x && make"}`, now, now); err != nil {
			t.Fatal(err)
		}
		in := map[string]any{"command": c.command}
		if err := Apply(h.DB, h.Home, "w", c.event, map[string]any{"tool_name": c.tool, "tool_input": in}, "r"+strconv.Itoa(i), now+int64(i)); err != nil {
			t.Fatal(err)
		}
		if got := open() == 0; got != c.closes {
			t.Fatalf("%+v: closed %v", c, got)
		}
		if n := count(t, h.DB, "SELECT COUNT(*) FROM prompt_blocks WHERE answer_label = 'Answered in the terminal'"); (n == 1) != c.closes {
			t.Fatalf("%+v: %d labelled answered in the terminal", c, n)
		}
		_, _ = h.DB.Exec("DELETE FROM p_7031.prompt_blocks")
	}
}

func TestAStopAsksForTheNudgeBeforeItIsRecordedAndAPostToolUseTellsBackground(t *testing.T) {
	h := testRecorder(t)
	var order []string
	h.Nudge = func(agent string, raw map[string]any) string {
		order = append(order, "nudge")
		if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w' AND kind = 'Stop'"); n != 0 {
			t.Errorf("the Stop was recorded before the nudge was asked: %d", n)
		}
		return "answer it"
	}
	h.Background = func(agent string, raw map[string]any) { order = append(order, "background:"+agent) }
	call := func(kind, rid string) map[string]any {
		t.Helper()
		got, err := h.record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": kind, "at": json.Number(strconv.FormatInt(time.Now().Unix(), 10)),
			"data": map[string]any{}, "request_id": rid})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if got := call("Stop", "s1"); got["nudge"] != "answer it" {
		t.Fatalf("result %v", got)
	}
	if got := call("PostToolUse", "p1"); got["nudge"] != nil {
		t.Fatalf("a PostToolUse is nudged: %v", got)
	}
	if want := "nudge background:w"; strings.Join(order, " ") != want {
		t.Fatalf("order %v, want %s", order, want)
	}
}

func TestInterruptRecordsAStopWithoutAskingForANudge(t *testing.T) {
	h := testRecorder(t)
	h.Nudge = func(string, map[string]any) string {
		t.Fatal("an interrupt asked for a nudge")
		return ""
	}
	_, err := h.record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "Stop", "at": json.Number(strconv.FormatInt(time.Now().Unix(), 10)),
		"data": map[string]any{"hook_event_name": "Interrupt"}, "request_id": "interrupt"})
	if err != nil {
		t.Fatal(err)
	}
	if got := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE kind = 'Stop'"); got != 1 {
		t.Errorf("recorded %d stops", got)
	}
}

func TestATurnsEndIsToldOnceApplied(t *testing.T) {
	h := testRecorder(t)
	var told []string
	h.TurnEnded = func(agent string, end db.TurnEnd) { told = append(told, agent+":"+end.Kind+":"+end.Launch) }
	for i, kind := range []string{"PostToolUse", "Stop", "StopFailure", "SubagentStop", "SessionEnd"} {
		if err := h.apply("w", kind, map[string]any{"handline_launch": "launch"}, "t"+strconv.Itoa(i), time.Now().Unix()); err != nil {
			t.Fatal(err)
		}
	}
	if want := "w:Stop:launch w:StopFailure:launch w:SessionEnd:launch"; strings.Join(told, " ") != want {
		t.Fatalf("told %v, want %s", told, want)
	}
}

func TestTurnEndCarriesHookIdentityAndTime(t *testing.T) {
	h := testRecorder(t)
	var got db.TurnEnd
	h.TurnEnded = func(_ string, end db.TurnEnd) { got = end }
	data := map[string]any{"handline_launch": "launch", "session_id": "session", "turn_id": "turn", "hook_us": json.Number("1234567"), "inferred_turn": true}
	if err := h.apply("w", "StopFailure", data, "failure", 123); err != nil {
		t.Fatal(err)
	}
	want := (db.TurnEnd{Kind: "StopFailure", Launch: "launch", Session: "session", TurnID: "turn", HookUS: 1234567, At: 123, Inferred: true})
	if got != want {
		t.Fatalf("turn end=%+v want=%+v", got, want)
	}
}

// A tool use moves a queued row to RUNNING unless the move machinery queued it: its park reason says so, not its detail's words.
func TestAToolUseLeavesAMovingRowQueued(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	for agent, reason := range map[string]any{"mover": "moving", "worded": nil} {
		if _, err := h.DB.Exec("INSERT INTO agent_state(agent, state, detail, updated, park_reason) VALUES(?, 'QUEUED', 'moving a -> b', 0, ?)", agent, reason); err != nil {
			t.Fatal(err)
		}
		if err := h.apply(agent, "PostToolUse", map[string]any{"tool_name": "Bash"}, "r-"+agent, now); err != nil {
			t.Fatal(err)
		}
	}
	for agent, want := range map[string]string{"mover": "QUEUED", "worded": "RUNNING"} {
		var got string
		if err := h.DB.QueryRow("SELECT state FROM agent_state WHERE agent = ?", agent).Scan(&got); err != nil || got != want {
			t.Errorf("%s: %q %v, want %s", agent, got, err, want)
		}
	}
}

// A background subagent's tool calls after its agent's Stop leave the row idle: only the agent's own calls say it is mid-turn.
func TestASubagentsToolUseLeavesTheRowIdle(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	if _, err := h.DB.Exec("INSERT INTO agent_state(agent, state, detail, updated) VALUES('w', 'IDLE', 'idle', 0)"); err != nil {
		t.Fatal(err)
	}
	state := func() string {
		var s string
		if err := h.DB.QueryRow("SELECT state FROM agent_state WHERE agent = 'w'").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	if err := h.apply("w", "PostToolUse", map[string]any{"tool_name": "Bash", "agent_id": "a1b2", "agent_type": "general-purpose"}, "s1", now); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "IDLE" {
		t.Fatalf("a subagent's call moved the row to %s", got)
	}
	if err := h.apply("w", "PostToolUse", map[string]any{"tool_name": "Bash"}, "s2", now); err != nil {
		t.Fatal(err)
	}
	if got := state(); got != "RUNNING" {
		t.Fatalf("the agent's own call left the row %s", got)
	}
}

func TestAStopKeepsWhatItSaidStillRunsCutShort(t *testing.T) {
	h := testRecorder(t)
	long := strings.Repeat("x", 300)
	tasks := []any{map[string]any{"id": "b1", "type": "shell", "status": "running", "description": "", "command": "curl -H 'Authorization: x'", "output_file": "/tmp/o"},
		"not an entry", map[string]any{"id": "a1", "type": "local_agent", "status": "running", "description": long}}
	for i := 0; i < 30; i++ {
		tasks = append(tasks, map[string]any{"id": "c" + strconv.Itoa(i), "type": "shell", "status": "completed"})
	}
	if err := Apply(h.DB, h.Home, "w", "Stop", map[string]any{"background_tasks": tasks}, "a", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	var raw string
	h.DB.QueryRow("SELECT json_extract(payload, '$.background_tasks') FROM events WHERE agent = 'w' AND kind = 'Stop'").Scan(&raw)
	var got []map[string]string
	if err := json.Unmarshal([]byte(raw), &got); err != nil || len(got) != 20 || strings.Contains(raw, "Authorization") {
		t.Fatalf("%d kept (%v): %s", len(got), err, raw)
	}
	if b := got[0]; len(b) != 3 || b["id"] != "b1" || b["status"] != "running" { // no empty description, no command, no output_file
		t.Fatalf("the shell %v", b)
	}
	if a := got[1]; a["id"] != "a1" || len([]rune(a["description"])) != 100 { // the string entry is skipped
		t.Fatalf("the subagent %v", a)
	}
}

func TestASubagentStopKeepsItsIdentityForBackgroundRecovery(t *testing.T) {
	h := testRecorder(t)
	if err := Apply(h.DB, h.Home, "w", "SubagentStop", map[string]any{"session_id": "session", "agent_id": "child"}, "event", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := h.DB.QueryRow("SELECT json_extract(payload,'$.agent_id') FROM events WHERE agent='w' AND kind='SubagentStop'").Scan(&id); err != nil || id != "child" {
		t.Fatalf("agent id=%q err=%v", id, err)
	}
}

func TestAStopListingRunningWorkSetsTheBackgroundCursorsAtOnce(t *testing.T) {
	h := testRecorder(t)
	cursor := func(name string) (int64, int64) {
		var id, at int64
		h.DB.QueryRow("SELECT row_id, updated FROM cursors WHERE name = ?", name).Scan(&id, &at)
		return id, at
	}
	running := map[string]any{"id": "b1", "type": "shell", "status": "running"}
	hook := func(event, rid string, at int64, tasks ...any) {
		t.Helper()
		if err := Apply(h.DB, h.Home, "w", event, map[string]any{"background_tasks": tasks}, rid, at); err != nil {
			t.Fatal(err)
		}
	}
	stop := func(rid string, at int64, tasks ...any) { t.Helper(); hook("Stop", rid, at, tasks...) }
	now := time.Now().Unix()
	hook("SubagentStop", "s", now-40, running) // it carries the session's list too, mid-turn
	if id, _ := cursor("bgwork:w"); id != 0 {
		t.Fatal("a SubagentStop set the cursor")
	}
	stop("a", now-30, map[string]any{"id": "c1", "type": "shell", "status": "completed"})
	if id, _ := cursor("bgwork:w"); id != 0 {
		t.Fatal("a Stop with nothing running set the cursor")
	}
	stop("b", now-20, running, map[string]any{"id": "c1", "type": "shell", "status": "completed"})
	if id, at := cursor("bgwork:w"); id != 1 || at != now-20 {
		t.Fatalf("bgwork %d at %d", id, at)
	}
	if n, _ := cursor("bgcount:w"); n != 1 {
		t.Fatalf("bgcount %d", n)
	}
	stop("c", now-10, running, map[string]any{"id": "b2", "type": "shell", "status": "running"})
	if _, at := cursor("bgwork:w"); at != now-20 {
		t.Fatalf("the cursor lost when the work was first seen: %d", at)
	}
	if n, _ := cursor("bgcount:w"); n != 2 {
		t.Fatalf("bgcount %d", n)
	}
}

func TestASubagentStartPassesOnWhatTheAgentCallSaid(t *testing.T) {
	h := testRecorder(t)
	var got SubagentCall
	h.Subagent = func(_, _ string, m SubagentCall) (string, error) { got = m; return "", nil }
	if _, err := h.subagentStart(&rpc.Conn{}, map[string]any{"agent": "w", "session_id": "s", "description": "review the diff",
		"subagent_type": "general-purpose", "run_in_background": true, "defined": true}); err != nil {
		t.Fatal(err)
	}
	if got != (SubagentCall{Description: "review the diff", Type: "general-purpose", Background: true, Defined: true}) {
		t.Fatalf("%+v", got)
	}
}

// A tool call is no event, but the agent is heard: LastActivity moves with it, and only forward.
func TestAToolCallIsHeardWithoutAnEvent(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	for i, at := range []int64{now - 600, now, now - 60} {
		if err := h.apply("w", []string{"PostToolUse", "PostToolUseFailure", "PostToolUse"}[i], map[string]any{"tool_name": "Bash"}, "t"+strconv.Itoa(i), at); err != nil {
			t.Fatal(err)
		}
	}
	if last, ok, err := db.LastActivity(h.DB, "w"); err != nil || !ok || last != now {
		t.Fatalf("last heard %d %v %v, want %d", last, ok, err, now)
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM events WHERE agent = 'w'"); n != 0 {
		t.Fatalf("%d events from tool calls", n)
	}
}

func TestASimulatorBootIsKeptAndAWeekOldOneGoes(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	post := func(rid, command string, at int64) {
		t.Helper()
		raw := map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}}
		if command == "xcrun simctl boot x" {
			raw[Simulator] = true
		}
		if err := Apply(h.DB, h.Home, "w", "PostToolUse", raw, rid, at); err != nil {
			t.Fatal(err)
		}
	}
	post("old", "xcrun simctl boot x", now-8*24*3600)
	post("other", "tools/check.sh", now-20)
	post("boot", "xcrun simctl boot x", now-10)
	if n := count(t, h.DB, "SELECT COUNT(*) FROM simulator_runs WHERE agent = 'w' AND ended = ?", now-10); n != 1 {
		t.Errorf("%d boots kept", n)
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM simulator_runs"); n != 1 {
		t.Errorf("%d rows: the week-old one stayed or a call that booted nothing was kept", n)
	}
}

// A turn that ended on an error leaves the agent idle, so the wake for an idle agent with work sends it on; a usage limit says so.
func TestATurnEndedOnAnErrorLeavesTheAgentIdleAndSettled(t *testing.T) {
	h := testRecorder(t)
	h.Turns = &turns.Tracker{Agent: func(string) string { return "w" }}
	at := time.Now().Unix() - 10
	for i, c := range []struct{ err, detail string }{
		{"server_error", "its turn ended on an error: server_error"},
		{"rate_limit", "at its usage limit: rate_limit"},
	} {
		if err := h.apply("w", "UserPromptSubmit", map[string]any{}, "p"+strconv.Itoa(i), at); err != nil {
			t.Fatal(err)
		}
		if err := h.apply("w", "StopFailure", map[string]any{"error": c.err}, "f"+strconv.Itoa(i), at+1); err != nil {
			t.Fatal(err)
		}
		at += 2
		var state, detail string
		h.DB.QueryRow("SELECT state, detail FROM agent_state WHERE agent = 'w'").Scan(&state, &detail)
		if state != "IDLE" || detail != c.detail {
			t.Fatalf("%s: %s %q", c.err, state, detail)
		}
		// Only a usage limit may leave a dialog up: the screen is still read for one.
		if settled := h.Turns.Settled("%1"); settled != (c.err != "rate_limit") {
			t.Fatalf("%s: settled %v", c.err, settled)
		}
	}
}

// Only the bound session's SessionStart, UserPromptSubmit and Stop end the stop record, its tries too: a turn that ended on an error, a
// session that ended and a subagent's Stop are no proof the agent runs.
func TestOnlyASessionThatRunsEndsTheStopRecord(t *testing.T) {
	h := testRecorder(t)
	now := time.Now().Unix()
	for i, c := range []struct {
		kind  string
		raw   map[string]any
		ended bool
	}{{"StopFailure", nil, false}, {"SessionEnd", nil, false}, {"SubagentStop", nil, false}, {"Stop", map[string]any{"agent_id": "sub"}, false},
		{"Stop", nil, true}, {"UserPromptSubmit", nil, true}, {"SessionStart", nil, true}} {
		if _, _, err := sessionstate.Failed(h.DB, "w", sessionstate.Cause{Kind: verdict.StuckStart, What: "starts failed", Why: "no"}); err != nil {
			t.Fatal(err)
		}
		raw := map[string]any{}
		for k, v := range c.raw {
			raw[k] = v
		}
		if err := Apply(h.DB, h.Home, "w", c.kind, raw, strconv.Itoa(i), now+int64(i)); err != nil {
			t.Fatal(err)
		}
		row, _ := db.GetAgentState(h.DB, "w")
		if ended := !row.StopKind.Valid && row.StopTries == 0; ended != c.ended {
			t.Fatalf("%s %v: ended %v, want %v (tries %d)", c.kind, c.raw, ended, c.ended, row.StopTries)
		}
	}
}

// A push GitHub refused is kept for the agent and its machine, a push of that repository accepted after it clears it, and an older one
// does not.
func TestAGitHubRefusalIsKeptAndAnAcceptedPushClearsIt(t *testing.T) {
	h := testRecorder(t)
	if err := os.WriteFile(joined.NodeIDFile(h.Home), []byte("n1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	post := func(rid, outcome, repo string, at int64) {
		t.Helper()
		raw := map[string]any{"tool_name": "Bash", GitHubPush: map[string]any{"outcome": outcome, "repo": repo}}
		if err := Apply(h.DB, h.Home, "w", "PostToolUse", raw, rid, at); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(step string) {
		t.Helper()
		r, found, err := db.GitHubRefusalOf(h.DB, "w")
		if err != nil || !found || r.Repo != "acme/widgets" || r.Node != "n1" {
			t.Fatalf("%s: %+v %v %v", step, r, found, err)
		}
	}
	gone := func(step string) {
		t.Helper()
		if r, found, err := db.GitHubRefusalOf(h.DB, "w"); err != nil || found {
			t.Fatalf("%s: %+v %v", step, r, err)
		}
	}
	now := time.Now().Unix()
	post("a", "refused", "acme/widgets", now-30)
	kept("refused")
	post("b", "done", "acme/other", now-20)
	kept("another repository accepted")
	post("c", "done", "acme/widgets", now-40)
	kept("older accepted push")
	post("d", "done", "acme/widgets", now-10)
	gone("accepted")
}

// A fresh-eyes subagent's start keeps the pictures it was given, and its PostToolUse keeps its answer by tool_use_id; no other Agent call
// or tool is kept.
func TestAFreshEyesRunIsKeptFromItsStartAndItsPostToolUse(t *testing.T) {
	h := testRecorder(t)
	h.Subagent = func(_, _ string, _ SubagentCall) (string, error) { return "", nil }
	if _, err := h.DB.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, delivered_at) VALUES(1, 't', 'w', 'x', 1, 5)"); err != nil {
		t.Fatal(err)
	}
	h.FreshEyes = func(agent, session, id string, pictures []string) error {
		return fresheyes.RecordStart(h.DB, agent, session, id, pictures, 10)
	}
	start := func(typ, id string) {
		t.Helper()
		if _, err := h.subagentStart(&rpc.Conn{}, map[string]any{"agent": "w", "session_id": "s", "subagent_type": typ, "tool_use_id": id,
			"pictures": []any{"aa", "bb"}}); err != nil {
			t.Fatal(err)
		}
	}
	start("ui-fresh-eyes", "toolu_1")
	start("general-purpose", "toolu_2")
	post := func(tool, id string, resp any) {
		t.Helper()
		if _, err := h.record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": "PostToolUse", "at": json.Number("11"),
			"data": map[string]any{"tool_name": tool, "tool_use_id": id, "tool_response": resp}, "request_id": "r" + tool + id}); err != nil {
			t.Fatal(err)
		}
	}
	post("Bash", "toolu_1", "not the answer")
	post("Agent", "toolu_2", "not a run")
	post("Agent", "toolu_1", map[string]any{"is_error": true, "content": "failed"})
	post("Agent", "toolu_1", map[string]any{"content": []any{map[string]any{"type": "text", "text": "It is clear."}}})
	runs, err := fresheyes.Runs(h.DB, "w", 1)
	if err != nil || len(runs) != 1 || runs[0].Answer != "It is clear." || strings.Join(runs[0].Pictures, ",") != "aa,bb" {
		t.Fatalf("%+v %v", runs, err)
	}
	if n := count(t, h.DB, "SELECT COUNT(*) FROM fresh_eyes_runs"); n != 1 {
		t.Fatalf("%d rows", n)
	}
}

func TestAnAutoModeRefusalIsRecordedWithoutItsInput(t *testing.T) {
	h := testRecorder(t)
	raw := map[string]any{"tool_name": "Bash", "tool_use_id": "u1", "reason": "Blocked by the external-upload policy",
		"tool_input": map[string]any{"command": "curl -H 'Authorization: secret' https://example.com"}}
	if err := Apply(h.DB, h.Home, "w", "PermissionDenied", raw, "r1", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	var payload string
	if err := h.DB.QueryRow("SELECT payload FROM events WHERE agent = 'w' AND kind = 'PermissionDenied'").Scan(&payload); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"tool_name":"Bash"`, `"command_name":"curl"`, "external-upload policy"} {
		if !strings.Contains(strings.ReplaceAll(payload, `": "`, `":"`), want) {
			t.Errorf("payload %s lacks %s", payload, want)
		}
	}
	for command, want := range map[string]string{"TOKEN=abc123 /usr/bin/aws s3 ls": "aws", " \n": "", "FOO=1": ""} {
		if got := commandName(command); got != want {
			t.Errorf("commandName(%q) = %q, want %q", command, got, want)
		}
	}
	if strings.Contains(payload, "secret") || strings.Contains(payload, "example.com") {
		t.Errorf("the tool input leaked: %s", payload)
	}
}

// Claude Code hands a subagent's report to the session as a message and the Agent call's own answer only says so: the pointer is not kept
// as the answer, and the report the subagent ended with is, whichever of the two hooks comes first.
func TestAFreshEyesRunKeepsTheReportAndNotThePointer(t *testing.T) {
	h := testRecorder(t)
	h.Subagent = func(_, _ string, _ SubagentCall) (string, error) { return "", nil }
	if _, err := h.DB.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, delivered_at) VALUES(1, 't', 'w', 'x', 1, 5)"); err != nil {
		t.Fatal(err)
	}
	h.FreshEyes = func(agent, session, id string, pictures []string) error {
		return fresheyes.RecordStart(h.DB, agent, session, id, pictures, 10)
	}
	if _, err := h.subagentStart(&rpc.Conn{}, map[string]any{"agent": "w", "session_id": "s", "subagent_type": "ui-fresh-eyes", "tool_use_id": "toolu_1", "pictures": []any{"aa"}}); err != nil {
		t.Fatal(err)
	}
	record := func(kind string, data map[string]any) {
		t.Helper()
		if _, err := h.record(&rpc.Conn{}, map[string]any{"agent": "w", "kind": kind, "at": json.Number("11"), "data": data, "request_id": "r-" + kind}); err != nil {
			t.Fatal(err)
		}
	}
	pointer := `This agent's report was delivered to you as a message from "a1" (its SubagentHandback call). Read it there; it is not repeated here.`
	record("PostToolUse", map[string]any{"tool_name": "Agent", "tool_use_id": "toolu_1", "tool_response": pointer})
	if runs, _ := fresheyes.Runs(h.DB, "w", 1); len(runs) != 0 {
		t.Fatalf("the pointer was kept as the answer: %+v", runs)
	}
	record("SubagentStop", map[string]any{"session_id": "s", "agent_type": "ui-fresh-eyes", "last_assistant_message": "The sheet reads clearly."})
	runs, err := fresheyes.Runs(h.DB, "w", 1)
	if err != nil || len(runs) != 1 || runs[0].Answer != "The sheet reads clearly." {
		t.Fatalf("%+v %v", runs, err)
	}
	record("SubagentStop", map[string]any{"session_id": "s", "agent_type": "Explore", "last_assistant_message": "not a fresh-eyes run"})
	if n := count(t, h.DB, "SELECT COUNT(*) FROM fresh_eyes_runs WHERE answer = 'not a fresh-eyes run'"); n != 0 {
		t.Fatal("another type's report was kept")
	}
}
