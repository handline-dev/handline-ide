package db

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestStopBackgroundNeedsAnUninterruptedCurrentSession(t *testing.T) {
	for _, kind := range []string{"UserPromptSubmit", "StopFailure", "SessionStart", "SessionEnd"} {
		t.Run(kind, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','Stop','{"session_id":"s","background_tasks":[]}'), (11,'a',?, '{"session_id":"s"}')`, kind); err != nil {
				t.Fatal(err)
			}
			if _, known, err := StopBackground(q, "a", "s"); err != nil || known {
				t.Fatalf("later %s: known=%v err=%v", kind, known, err)
			}
		})
	}
}

func TestStopBackgroundOrdersHooksByBothArrivalAndStamp(t *testing.T) {
	for _, test := range []struct {
		name   string
		events sqltext.SQL
		known  bool
	}{
		{"start before", `(10,'a','SessionStart','{"session_id":"s","hook_us":10000001}'),(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[]}')`, true},
		{"prompt before", `(10,'a','UserPromptSubmit','{"session_id":"s","hook_us":10000001}'),(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[]}')`, true},
		{"prompt after", `(10,'a','Stop','{"session_id":"s","hook_us":10000001,"background_tasks":[]}'),(10,'a','UserPromptSubmit','{"session_id":"s","hook_us":10000002}')`, false},
		{"later arrives first", `(10,'a','UserPromptSubmit','{"session_id":"s","hook_us":10000002}'),(10,'a','Stop','{"session_id":"s","hook_us":10000001,"background_tasks":[]}')`, false},
		{"older replayed later", `(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[]}'),(10,'a','UserPromptSubmit','{"session_id":"s","hook_us":10000001}')`, false},
		{"equal stamps", `(10,'a','SessionStart','{"session_id":"s","hook_us":10000001}'),(10,'a','Stop','{"session_id":"s","hook_us":10000001,"background_tasks":[]}')`, false},
		{"missing stamp", `(10,'a','SessionStart','{"session_id":"s"}'),(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[]}')`, false},
		{"earlier second", `(9,'a','UserPromptSubmit','{"session_id":"s"}'),(10,'a','Stop','{"session_id":"s","background_tasks":[]}')`, true},
		{"later slow clock", `(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[]}'),(9,'a','SessionStart','{"session_id":"s","hook_us":9000001}')`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec(string("INSERT INTO events(ts,agent,kind,payload) VALUES " + test.events)); err != nil {
				t.Fatal(err)
			}
			running, known, err := StopBackground(q, "a", "s")
			if err != nil || known != test.known || running {
				t.Fatalf("running=%v known=%v err=%v", running, known, err)
			}
		})
	}
}

func TestStopBackgroundUsesOnlyTheSessionAndRemovesEndedSubagents(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','Stop','{"session_id":"s","background_tasks":[{"id":"child","status":"running"}]}')`); err != nil {
		t.Fatal(err)
	}
	if running, known, err := StopBackground(q, "a", "s"); err != nil || !known || !running {
		t.Fatalf("running=%v known=%v err=%v", running, known, err)
	}
	if _, known, err := StopBackground(q, "a", "other"); err != nil || known {
		t.Fatalf("other session known=%v err=%v", known, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(11,'a','SubagentStop','{"session_id":"s","agent_id":"child"}')`); err != nil {
		t.Fatal(err)
	}
	if running, known, err := StopBackground(q, "a", "s"); err != nil || !known || running {
		t.Fatalf("ended child: running=%v known=%v err=%v", running, known, err)
	}
}

func TestStopBackgroundRemovesOnlySubagentsProvenToHaveStoppedLater(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(10,'a','SubagentStop','{"session_id":"s","agent_id":"child","hook_us":10000001}'),
		(10,'a','Stop','{"session_id":"s","hook_us":10000002,"background_tasks":[{"id":"child","status":"running"}]}')`); err != nil {
		t.Fatal(err)
	}
	if running, known, err := StopBackground(q, "a", "s"); err != nil || !known || !running {
		t.Fatalf("earlier child: running=%v known=%v err=%v", running, known, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','SubagentStop','{"session_id":"s","agent_id":"child","hook_us":10000003}')`); err != nil {
		t.Fatal(err)
	}
	if running, known, err := StopBackground(q, "a", "s"); err != nil || !known || running {
		t.Fatalf("later child: running=%v known=%v err=%v", running, known, err)
	}
}

func TestStopBackgroundDoesNotAssumeATruncatedListIsComplete(t *testing.T) {
	q := open(t)
	tasks := strings.TrimSuffix(strings.Repeat(`{"id":"x","status":"completed"},`, 20), ",")
	payload := fmt.Sprintf(`{"session_id":"s","background_tasks":[%s]}`, tasks)
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(10,'a','Stop',?)", payload); err != nil {
		t.Fatal(err)
	}
	if _, known, err := StopBackground(q, "a", "s"); err != nil || known {
		t.Fatalf("truncated list known=%v err=%v", known, err)
	}
}

func TestStopBackgroundDoesNotUseAnOlderListAfterAnUnlistedStop(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(10,'a','Stop','{"session_id":"s","background_tasks":[]}'),
		(11,'a','Stop','{"session_id":"s"}')`); err != nil {
		t.Fatal(err)
	}
	if _, known, err := StopBackground(q, "a", "s"); err != nil || known {
		t.Fatalf("older list known=%v err=%v", known, err)
	}
}

func TestFailedTurnPromptProofOrdersByHookTime(t *testing.T) {
	for _, test := range []struct {
		name          string
		rows          sqltext.SQL
		first, second bool
	}{
		{"replayed", `(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a","hook_us":10000001}')`, false, true},
		{"in order", `(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a","hook_us":10000001}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}')`, false, true},
		{"equal", `(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a","hook_us":10000001}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000001}')`, false, false},
		{"unknown tie", `(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a"}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}')`, false, false},
		{"unknown older", `(9,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a"}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}')`, false, true},
		{"same turn twice", `(9,'a','UserPromptSubmit','{"session_id":"s","turn_id":"a","hook_us":9000001}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000001}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}')`, false, true},
		{"old rows older", `(9,'a','UserPromptSubmit','{"session_id":"s"}')`, true, true},
		{"old rows same second", `(11,'a','UserPromptSubmit','{"session_id":"s"}')`, false, false},
		{"rival with id", `(9,'a','UserPromptSubmit','{"session_id":"s"}'),(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"c","hook_us":10000002}')`, false, false},
		{"another session", `(10,'a','UserPromptSubmit','{"session_id":"s","turn_id":"b","hook_us":10000002}'),(11,'a','UserPromptSubmit','{"session_id":"other","turn_id":"a","hook_us":11000002}')`, false, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec(string("INSERT INTO events(ts,agent,kind,payload) VALUES " + test.rows)); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]bool{"a": test.first, "b": test.second} {
				got, err := MatchingFailedTurnPrompt(q, "a", "s", id, 11)
				if err != nil || got != want {
					t.Fatalf("%s proof=%v err=%v", id, got, err)
				}
			}
		})
	}
}
