package db

import (
	"fmt"
	"testing"
)

func TestTurnEndUsesOnlyNewerPromptsOfTheSameLaunch(t *testing.T) {
	for _, test := range []struct {
		name, launch, promptLaunch       string
		endAt, endUS, promptAt, promptUS int64
		want                             bool
	}{
		{"newer microseconds", "current", "current", 10, 100, 10, 101, false},
		{"older microseconds", "current", "current", 10, 101, 10, 100, true},
		{"tied microseconds", "current", "current", 10, 100, 10, 100, true},
		{"missing microseconds same second", "current", "current", 10, 0, 10, 0, true},
		{"missing microseconds newer second", "current", "current", 10, 0, 11, 0, false},
		{"only prompt microseconds", "current", "current", 10, 0, 11, 100, false},
		{"older launch clock ahead", "current", "old", 10, 100, 20, 200, true},
		{"untagged newer prompt", "", "", 10, 0, 11, 0, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','session_prepared',?)", fmt.Sprintf(`{"launch":%q}`, test.launch)); err != nil {
				t.Fatal(err)
			}
			payload := fmt.Sprintf(`{"handline_launch":%q,"hook_us":%d}`, test.promptLaunch, test.promptUS)
			if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(?,'agent','UserPromptSubmit',?)", test.promptAt, payload); err != nil {
				t.Fatal(err)
			}
			for _, kind := range []string{"Stop", "StopFailure", "SessionEnd"} {
				got, err := EndsCurrentTurn(q, "agent", TurnEnd{Kind: kind, Launch: test.launch, At: test.endAt, HookUS: test.endUS})
				if err != nil || got != test.want {
					t.Fatalf("%s: current=%v error=%v want=%v", kind, got, err, test.want)
				}
			}
		})
	}
}

func TestTurnEndIgnoresHooksBeforePreparationAndOtherKinds(t *testing.T) {
	q := open(t)
	for _, event := range []struct {
		at            int
		kind, payload string
	}{
		{100, "UserPromptSubmit", `{"handline_launch":"current","hook_us":1000}`},
		{1, "session_prepared", `{"launch":"current"}`},
		{100, "PostToolUse", `{"handline_launch":"current","hook_us":1000}`},
	} {
		if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(?,'agent',?,?)", event.at, event.kind, event.payload); err != nil {
			t.Fatal(err)
		}
	}
	if current, err := EndsCurrentTurn(q, "agent", TurnEnd{Kind: "Stop", Launch: "current", At: 10, HookUS: 100}); err != nil || !current {
		t.Fatalf("current=%v error=%v", current, err)
	}
}

func TestInferredTurnEndNeedsItsPrompt(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(1,'agent','session_prepared','{"launch":"current"}'),
		(2,'agent','UserPromptSubmit','{"session_id":"s","turn_id":"one","handline_launch":"current","hook_us":2000000}'),
		(3,'agent','UserPromptSubmit','{"session_id":"s","turn_id":"two","handline_launch":"current","hook_us":3000000}')`); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		turn string
		want bool
	}{{"one", false}, {"two", true}} {
		got, err := EndsCurrentTurn(q, "agent", TurnEnd{Kind: "StopFailure", Launch: "current", Session: "s", TurnID: test.turn, At: 4, Inferred: true})
		if err != nil || got != test.want {
			t.Fatalf("turn=%s current=%v error=%v", test.turn, got, err)
		}
	}
}
