package reads

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

func logAt(t *testing.T, e *Env, at int64, agent, kind, payload string) {
	t.Helper()
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, ?)", at, agent, kind, payload)
}

// logText is agent.log's answer, a line each: its text, " x<times>" for a repeat.
func logText(t *testing.T, s *rpc.Server, c rpc.Caller, params map[string]any) (string, bool) {
	t.Helper()
	got, err := s.Dispatch(c, "t", "", "agent.log", params)
	if err != nil {
		t.Fatal(err)
	}
	out := got.(map[string]any)
	var lines []string
	for _, l := range out["lines"].([]map[string]any) {
		line := l["text"].(string)
		if n, ok := l["times"]; ok {
			line += fmt.Sprintf(" x%v", n)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), out["more"].(bool)
}

func started(task int) string { return fmt.Sprintf("started T%d", task) }

func logServer(e *Env) *rpc.Server {
	s := rpc.NewServer(nil, "x", 0, "local", func(string, ...any) {})
	Register(s, *e)
	return s
}

func TestAgentLogBuildsEachLineFromNamedFieldsOnly(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	task, err := db.AddRequest(e.DB, db.NewRequest{Requester: "p1", Target: bob, Body: "SECRET body", Kind: "task"})
	if err != nil {
		t.Fatal(err)
	}
	say, err := db.AddRequest(e.DB, db.NewRequest{Requester: "p1", Target: bob, Body: "SECRET say", Kind: "say"})
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'SECRET title', ?, 'p1', 0)", bob)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(7, ?)", task)
	now := time.Now().Unix() - 100
	events := []struct{ kind, payload string }{
		{"SessionStart", `{"source":"startup","model":"opus","prompt":"SECRET","cwd":"SECRET","session_id":"SECRET"}`},
		{"rpc_write", `{"method":"SECRET"}`},
		{"verb_chain", `{"argv":"SECRET"}`},
		{"Stop", `{"model":"SECRET"}`},
		{"notified", fmt.Sprintf(`{"request_id":%d}`, say)},
		{"UserPromptSubmit", `{"prompt":"SECRET"}`},
		{"comment_add", `{"now":"SECRET","task_id":7}`},
		{"landed", fmt.Sprintf(`{"request_id":%d,"after_s":2,"text":"SECRET"}`, task)},
		{"landed", fmt.Sprintf(`{"request_id":%d}`, say)},
		{"wake_dropped", `{"why":"Waiting: Mini is offline."}`},
		{"wake_dropped", `{"why":"Waiting: Mini is offline."}`},
		{"wake_dropped", `{"why":"Waiting: Mini is offline."}`},
		{"wake_failed", `{"why":"no session started; the terminal is alive (screen: SECRET-CODE | Continue)","resume_session":"SECRET"}`},
		{"PermissionDenied", `{"tool_name":"Bash","reason":"SECRET","command":"SECRET"}`},
		{"StopFailure", `{"error":"rate_limit","error_details":"SECRET"}`},
		{"stop", `{"kind":"wake","tries":1,"needed":false,"why":"one try"}`},
		{"stop", `{"kind":"wake","tries":3,"needed":true,"why":"no session","facts":"SECRET"}`},
		{"heal_step", `{"step":2,"ok":true,"said":"SECRET","trouble":"SECRET"}`},
	}
	for i, ev := range events {
		logAt(t, e, now+int64(i), bob, ev.kind, ev.payload)
	}
	got, more := logText(t, logServer(e), rpc.Caller{Kind: "agent", Key: bob, Role: "agent"}, map[string]any{"agent": bob})
	name := db.MsgName(e.DB, say)
	want := "session started (startup) on opus\ndelivered T7: typed in\ndelivered " + name + ": typed in\n" +
		"not started: Waiting: Mini is offline. x3\nstart failed: no session started; the terminal is alive\n" +
		"permission denied: Bash\nturn failed: rate_limit\n" +
		"stuck, needs a person: " + verdict.StuckWake.Title() + ": no session\nthe daemon tried to fix it (restart in a new terminal): worked"
	if got != want || more {
		t.Errorf("more %v, log:\n%s\nwant:\n%s", more, got, want)
	}
}

// Every kind's line, given a payload whose every string field it does not name is marked, prints none of the marks.
func TestNoLogLinePrintsAFieldItDoesNotName(t *testing.T) {
	t.Parallel()
	payload := map[string]any{}
	for _, k := range []string{"prompt", "body", "text", "note", "summary", "command", "cwd", "argv", "chain", "content", "description",
		"transcript_path", "session_id", "session", "resume_session", "output", "error_details", "said", "comment", "lines", "now", "was", "title"} {
		payload[k] = "SECRET"
	}
	payload["needed"] = true // a stop that asks for no person has no line
	for kind, line := range logKinds {
		got := line(logEvent{payload: payload, work: func(int64) string { return "a message" }, account: func(n string) string { return n }})
		if got == "" || strings.Contains(got, "SECRET") {
			t.Errorf("%s: %q", kind, got)
		}
	}
}

func TestAgentLogKeepsTheLastLinesOfTimeAndOfASpan(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	now := time.Now().Unix()
	logAt(t, e, now-3*3600, bob, "task_start", `{"task_id":1}`)
	for i := range 300 {
		logAt(t, e, now-1000+int64(i), bob, "task_start", fmt.Sprintf(`{"task_id":%d}`, 100+i))
	}
	logAt(t, e, now-2000, bob, "task_start", `{"task_id":2}`) // a late event: newest id, older time
	s, owner := logServer(e), rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}

	got, more := logText(t, s, owner, map[string]any{"agent": bob})
	if lines := strings.Split(got, "\n"); !more || len(lines) != logLines || lines[0] != started(360) || lines[39] != started(399) {
		t.Errorf("default: more %v, %d lines\n%s", more, len(lines), got)
	}
	got, more = logText(t, s, owner, map[string]any{"agent": bob, "since": json.Number("3600")})
	lines := strings.Split(got, "\n")
	if more || len(lines) != 301 || lines[0] != "started T2" || lines[1] != started(100) || lines[300] != started(399) {
		t.Errorf("an hour: more %v, %d lines, %q", more, len(lines), lines[:2])
	}
	for i := range logCap {
		logAt(t, e, now-500, bob, "task_start", fmt.Sprintf(`{"task_id":%d}`, 1000+i))
	}
	got, more = logText(t, s, owner, map[string]any{"agent": bob, "since": json.Number("86400")})
	if lines := strings.Split(got, "\n"); !more || len(lines) != logCap || lines[logCap-1] != started(1499) {
		t.Errorf("the cap: more %v, %d lines", more, len(lines))
	}
}

// A repeat is one line however often it happened, so the read stops at logScan events and says older ones were left.
func TestAgentLogReadsNoMoreThanItsScan(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < ?) "+
		"INSERT INTO events(ts, agent, kind, payload) SELECT ?, ?, 'wake_dropped', '{\"why\":\"offline\"}' FROM n", logScan+logBatch, time.Now().Unix(), bob)
	got, more := logText(t, logServer(e), rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}, map[string]any{"agent": bob})
	if want := fmt.Sprintf("not started: offline x%d", logScan); got != want || !more {
		t.Errorf("more %v: %q, want %q", more, got, want)
	}
}

// Who reads whom is agent.get's rule: an agent that is none of the team's is refused, and a person who reads bob through a seat of
// theirs reads the seat's log, never bob's.
func TestAgentLogShowsAPersonOnlyWhatAgentGetShows(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	seat, err := team.SeatFor(e.DB, bob, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	logAt(t, e, time.Now().Unix(), bob, "task_start", `{"task_id":1}`)
	logAt(t, e, time.Now().Unix(), seat, "task_start", `{"task_id":2}`)
	s := logServer(e)
	kim := rpc.Caller{Kind: "person", Key: "p2", Role: "member"}
	if got, _ := logText(t, s, kim, map[string]any{"agent": bob}); got != "started T2" {
		t.Errorf("Kim: %q", got)
	}
	if got, _ := logText(t, s, rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}, map[string]any{"agent": bob}); got != "started T1" {
		t.Errorf("the owner: %q", got)
	}
	for _, method := range []string{"agent.get", "agent.log"} {
		if _, err := s.Dispatch(kim, "t", "", method, map[string]any{"agent": "a999"}); err == nil {
			t.Errorf("%s of no agent of the team was answered", method)
		}
	}
}
