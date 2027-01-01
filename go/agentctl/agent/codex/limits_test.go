package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

// placeRollout puts a fixture rollout under home's sessions as codex files it, written at mod.
func placeRollout(t *testing.T, home, day, fixture string, mod time.Time) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, "sessions", day)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "rollout-"+strings.TrimSuffix(fixture, ".jsonl")+".jsonl")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mod, mod); err != nil {
		t.Fatal(err)
	}
	return p
}

// The reading is the last token_count's rate_limits in the rollout written last, whatever day folder it is filed under (a resume appends
// to the rollout it began in). Fixtures are what codex 0.174 wrote: a free plan's one daily window, and a turn refused at a 5h limit.
func TestTheReadingIsTheNewestRolloutsLastRateLimits(t *testing.T) {
	home := t.TempDir()
	now := time.Now()
	placeRollout(t, home, "2026/12/14", "rollout-wall.jsonl", now.Add(-time.Hour))
	placeRollout(t, home, "2026/12/12", "rollout-limits.jsonl", now)
	l, ok := Account{}.Limits(home)
	want := []agent.LimitWindow{{Minutes: 1440, Pct: 0, Reset: 1797294213}}
	if !ok || l.Reached != "" || len(l.Windows) != 1 || l.Windows[0] != want[0] || l.At != 1797207816 || l.Plan != "free" {
		t.Fatalf("%v %+v", ok, l)
	}

	placeRollout(t, home, "2026/12/14", "rollout-wall.jsonl", now.Add(time.Minute))
	l, ok = Account{}.Limits(home)
	if !ok || l.Reached != "rate_limit_reached" || len(l.Windows) != 2 || l.Windows[0].Minutes != 300 || l.Windows[0].Pct != 100 ||
		l.Windows[1].Minutes != 10080 || l.Windows[1].Pct != 40 {
		t.Fatalf("%v %+v", ok, l)
	}
}

// An account no session has run on yet has no reading: unknown, not empty.
func TestAnAccountWithNoRolloutHasNoReading(t *testing.T) {
	home := t.TempDir()
	if _, ok := (Account{}).Limits(home); ok {
		t.Fatal("a reading from no rollout")
	}
	p := filepath.Join(home, "sessions", "2026", "12", "14", "rollout-x.jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{"type":"session_meta","payload":{}}`+"\n"+`{"type":"event_msg","payload":{"type":"token_count","info":null,"rate_limits":null}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := (Account{}).Limits(home); ok {
		t.Fatal("a reading from a rollout that names none")
	}
}

// A turn refused at the limit ends with a task_complete carrying usage_limit_exceeded, and no hook: that is the wall. A turn that ended
// well is none.
func TestATurnRefusedAtTheLimitIsTheWall(t *testing.T) {
	home := t.TempDir()
	wall := placeRollout(t, home, "2026/12/14", "rollout-wall.jsonl", time.Now())
	s, ok := Account{}.FailedTurn(wall)
	if !ok || s.TurnID != "01a271f0-5970-7ec2-9593-688af204d2d5" || s.At != 1797207906 || !strings.Contains(s.Why, "usage limit") {
		t.Fatalf("%v %+v", ok, s)
	}
	fine := placeRollout(t, home, "2026/12/12", "rollout-limits.jsonl", time.Now())
	if s, ok := (Account{}).FailedTurn(fine); ok {
		t.Fatalf("%+v", s)
	}
	if _, ok := (Account{}).FailedTurn(filepath.Join(home, "none.jsonl")); ok {
		t.Fatal("a wall from no transcript")
	}
	const sid = "01a271f0-591a-7823-a767-f59c0407bffb"
	named := filepath.Join(home, "sessions", "2026", "12", "14", "rollout-2026-12-14T09-25-06-"+sid+".jsonl")
	if err := os.WriteFile(named, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := (Account{}).Transcript(home, sid); got != named || (Account{}).Transcript(home, "other") != "" || (Account{}).Transcript(home, "*") != "" {
		t.Fatalf("transcript %q", got)
	}
}

// A last line past the first tail read is found by reading a longer one.
func TestTheLastLineIsFoundPastTheFirstTail(t *testing.T) {
	p := filepath.Join(t.TempDir(), "r.jsonl")
	big := `{"type":"response_item","payload":{"text":"` + strings.Repeat("x", tailStart) + `"}}`
	if err := os.WriteFile(p, []byte(`{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":5,"error":{"message":"m","codex_error_info":"usage_limit_exceeded"}}}`+"\n"+big+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, ok := (Account{}).FailedTurn(p); !ok || s.TurnID != "t1" {
		t.Fatalf("%v %+v", ok, s)
	}
}

// What a failed turn's codex_error_info says: whether another try may pass it, and the name a StopFailure gives it.
func TestAFailedTurnIsNamedByItsError(t *testing.T) {
	for info, want := range map[string]struct {
		name    string
		mayPass bool
	}{
		`"model_not_found"`: {"model_not_found", false},
		`"unauthorized"`:    {"authentication_failed", false},
		`{"http_connection_failed":{"http_status_code":401}}`: {"authentication_failed", false},
		`{"http_connection_failed":{"http_status_code":403}}`: {"server_error", true},
		`"server_overloaded"`:     {"overloaded", true},
		`"internal_server_error"`: {"server_error", true},
		`"other"`:                 {"server_error", true},
		`null`:                    {"server_error", true},
	} {
		p := filepath.Join(t.TempDir(), "r.jsonl")
		line := `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":5,"error":{"message":"m","codex_error_info":` + info + `}}}`
		if err := os.WriteFile(p, []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		got, ok := Account{}.FailedTurn(p)
		if !ok || got.Error != want.name || got.MayPass != want.mayPass {
			t.Errorf("%s: %v %+v", info, ok, got)
		}
	}
}

func TestAnUnreadableLoginEndsTheTurnAsAnAuthenticationFailure(t *testing.T) {
	p := filepath.Join(t.TempDir(), "turn.jsonl")
	line := `{"type":"event_msg","payload":{"type":"task_complete","turn_id":"t1","completed_at":5,"error":{"message":"failed to deserialize CLI auth from file: EOF while parsing a value at line 1 column 0","codex_error_info":"other"}}}`
	if err := os.WriteFile(p, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := (Account{}).FailedTurn(p)
	if !ok || got.Error != "authentication_failed" || got.MayPass {
		t.Fatalf("%v %+v", ok, got)
	}
}
