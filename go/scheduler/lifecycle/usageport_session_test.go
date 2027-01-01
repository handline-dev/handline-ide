package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/sessionstate"
)

func TestSessionReadingUsesTheCurrentLaunchOnItsMachine(t *testing.T) {
	q := openDB(t)
	if err := sessionstate.Terminal(q, "a", "runner:%1", "/work"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{\"launch\":\"one\",\"node\":\"runner\"}'), (2,'a','SessionStart','{\"handline_launch\":\"one\",\"session_id\":\"remote\"}')"); err != nil {
		t.Fatal(err)
	}
	pct, used := 80, int64(80)
	reading := &usage.AccountStatus{SessionID: "local-old", CtxPct: &pct, CtxUsed: &used, CtxSize: 100, Transcript: "/old"}
	remote, tagged, same := FilterSessionReading(q, "a", reading)
	if !remote || !tagged || !same || reading.SessionID != "remote" || reading.CtxPct != nil || reading.CtxUsed != nil || reading.Transcript != "" {
		t.Fatalf("reading %+v remote=%v tagged=%v same=%v", reading, remote, tagged, same)
	}
	if err := sessionstate.Terminal(q, "a", "%2", "/work"); err != nil {
		t.Fatal(err)
	}
	reading = &usage.AccountStatus{SessionID: "local-old", CtxPct: &pct}
	remote, tagged, same = FilterSessionReading(q, "a", reading)
	if remote || !tagged || same || reading.SessionID != "" || reading.CtxPct != nil {
		t.Fatalf("moved back: %+v remote=%v tagged=%v same=%v", reading, remote, tagged, same)
	}
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(3,'a','session_prepared','{\"launch\":\"two\",\"node\":\"\"}')"); err != nil {
		t.Fatal(err)
	}
	reading = &usage.AccountStatus{SessionID: "local-old", CtxPct: &pct}
	_, _, same = FilterSessionReading(q, "a", reading)
	if !same || reading.SessionID != "" || reading.CtxPct != nil {
		t.Fatalf("before local start: %+v", reading)
	}
}

func TestStatusAdapterUsesOnlyLiveLocalSessionFallback(t *testing.T) {
	q := openDB(t)
	if err := sessionstate.Terminal(q, "a", "%1", "/work"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'a','session_prepared','{\"launch\":\"one\",\"node\":\"\"}')"); err != nil {
		t.Fatal(err)
	}
	status := StatusAdapter{Q: q, Env: &usage.Env{Home: t.TempDir()}, LocalSession: func(string) string { return "live" }}
	if got := status.ReadForAgent("a", "").SessionID; got != "live" {
		t.Fatalf("local session = %q", got)
	}
	if err := sessionstate.Terminal(q, "a", "runner:%2", "/work"); err != nil {
		t.Fatal(err)
	}
	if got := status.ReadForAgent("a", "").SessionID; got != "" {
		t.Fatalf("runner session = %q", got)
	}
}
