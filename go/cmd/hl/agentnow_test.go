package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// fixtureNow is the fixtures' clock: 2026-10-01 12:00 UTC.
var fixtureNow = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC).Unix()

func view(t *testing.T, s string) obj {
	t.Helper()
	var v obj
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

const (
	workingView = `{"state":"running","state_since":"2026-10-01T11:48:00Z","kind":"opus high","account":"main",
		"status":{"state":"running","reason":"turn","text":"working"},
		"doing":{"text":"Bash Run the Go tests","at":"2026-10-01T11:59:30Z"},
		"background":[{"kind":"shell","label":"check.sh","since":"2026-10-01T11:56:00Z"},
			{"kind":"subagent","label":"go-reviewer","since":"2026-10-01T11:58:00Z","foreground":true}],
		"task":{"id":7,"title":"Fix it"},"steps":{"done":2,"total":5},"needs_you":null,"handoff":null}`
	waitingView = `{"state":"waiting","state_since":"2026-10-01T11:55:00Z",
		"status":{"state":"waiting","reason":"you","text":"needs you Bash"},"doing":null,"background":[],
		"needs_you":{"kind":"permission","since":"2026-10-01T11:55:00Z","title":"Waiting for your OK","text":"Bash wants to run make","source":"hook"}}`
	idleView = `{"state":"idle","state_since":"2026-10-01T10:00:00Z","status":{"state":"idle","reason":"none","text":"idle"},
		"doing":null,"background":[],"task":null,"needs_you":null,"handoff":null}`
)

func TestTheNowLineSaysStateAgeToolAndBackground(t *testing.T) {
	for _, c := range []struct{ name, view, want string }{
		{"working", workingView, "RUNNING 12m · Bash Run the Go tests, 30s ago · background: check.sh 4m (+1 more)"},
		{"waiting on the founder", waitingView, "WAITING 5m · needs you: Waiting for your OK"},
		{"idle", idleView, "IDLE 2h"},
		{"idle with background work", `{"state":"idle","state_since":"2026-10-01T11:50:00Z",
			"status":{"state":"idle","reason":"background","text":"dev server"},
			"background":[{"kind":"shell","label":"dev server","since":"2026-10-01T11:50:00Z"}]}`, "IDLE 10m · background: dev server 10m"},
		{"handing off", `{"state":"running","state_since":"2026-10-01T11:58:00Z","doing":{"text":"Bash x","at":"2026-10-01T11:57:00Z"},
			"status":{"state":"running","reason":"handoff","text":"handing off to a new session","since":"2026-10-01T11:59:00Z"},
			"handoff":{"cause":"usage","phase":"writing","since":"2026-10-01T11:58:00Z"}}`, "RUNNING 60s · handoff writing"},
		{"a tool call with no time", `{"state":"running","status":{"state":"running","reason":"turn","text":"working"},"doing":{"text":"Read"}}`,
			"RUNNING · Read"},
		{"off", `{"state":"no_terminal","state_since":"2026-10-01T11:59:00Z","status":{"state":"off","reason":"none","text":"no terminal"}}`,
			"OFF 60s · no terminal"},
	} {
		if got := nowLine(view(t, c.view), fixtureNow); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestAgentLinesShowTaskJobsAndWhatWaitsOnAPerson(t *testing.T) {
	got := strings.Join(agentLines("ui", view(t, workingView), "ui", fixtureNow), "\n")
	want := `ui   opus high   on main
now   RUNNING 12m · Bash Run the Go tests, 30s ago · background: check.sh 4m (+1 more)
task  T7 Fix it   steps 2/5   turn ui
background
  shell  check.sh  4m
  subagent (turn waits on it)  go-reviewer  2m`
	if got != want {
		t.Errorf("working:\n%s", got)
	}
	labelled := strings.Replace(workingView, `"account":"main",`, `"account":"main","account_label":"Work",`, 1)
	if got := agentLines("ui", view(t, labelled), "ui", fixtureNow); got[0] != "ui   opus high   on Work" {
		t.Errorf("labelled account: %q", got[0])
	}
	got = strings.Join(agentLines("ui", view(t, waitingView), "", fixtureNow), "\n")
	if !strings.Contains(got, "needs you  Waiting for your OK (permission) 5m: Bash wants to run make") || strings.Contains(got, "task ") {
		t.Errorf("waiting:\n%s", got)
	}
	noText := strings.Replace(waitingView, `"text":"Bash wants to run make"`, `"text":null`, 1)
	if got := agentLines("ui", view(t, noText), "", fixtureNow); !slices.Contains(got, "needs you  Waiting for your OK (permission) 5m") {
		t.Errorf("waiting, no text: %q", got)
	}
	if got := agentLines("ui", view(t, idleView), "", fixtureNow); len(got) != 3 || got[2] != "last activity 2h ago" {
		t.Errorf("idle: %q", got)
	}
}

// hl agent reads the agent by the name typed, its task's turn from task.get, and names a seat's agent from agents.list.
func TestAgentReadsTheViewItsTurnAndItsSeatsAgent(t *testing.T) {
	r := newRig(t)
	seat := strings.Replace(workingView, `"kind":"opus high"`, `"kind":"opus high","hired_from":"a2"`, 1)
	calls := r.daemon(map[string]string{
		"agent.get":   seat,
		"task.get":    `{"id":7,"to":"ui","acting":"human"}`,
		"agents.list": `{"agents":[{"key":"a2","name":"ui"}]}`,
	})
	out, errs, code := r.run(asAgent, "agent", "other/ui-2")
	if code != 0 || errs != "" {
		t.Fatalf("%d %q %q", code, out, errs)
	}
	if !strings.HasPrefix(out, "other/ui-2   opus high   on main   seat of other/ui\nnow   RUNNING ") || !strings.Contains(out, "turn human") {
		t.Errorf("agent:\n%s", out)
	}
	if got := sent(calls()); !strings.Contains(strings.Join(got, "\n"), `agent.get {"agent":"other/ui-2"}`) {
		t.Errorf("calls %v", got)
	}
	r = newRig(t)
	r.daemon(map[string]string{"agent.get": seat, "task.get": `error: down`, "agents.list": `{"agents":[]}`})
	out, _, code = r.run(asAgent, "agent", "ui-2")
	if code != 0 || !strings.HasPrefix(out, "ui-2   opus high   on main\n") || strings.Contains(out, "a2") || strings.Contains(out, "   turn ") {
		t.Errorf("a seat whose agent is not found, a task that cannot be read:\n%s", out)
	}
	if _, _, code := r.run(asAgent, "agent"); code != 2 {
		t.Errorf("no name: exit %d", code)
	}
}

// hl team draws each row with the now line, its state's age included; hl task show puts the holder's under now.
func TestTeamAndTaskShowCarryTheNowLine(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{
		"team.get": `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui"}]}`,
		"agents.list": `{"agents":[{"key":"a2","started":true,"has_repo":true,"has_terminal":true,"state":"idle",
			"state_since":"2020-01-01T00:00:00Z","status":{"state":"idle","reason":"none","text":"idle"}}]}`,
		"whoami":    `{"caller":{"kind":"agent","name":"a1"}}`,
		"task.get":  `{"id":7,"title":"Fix it","state":"doing","to":"ui","from":"one","priority":1,"created":"2026-10-01T10:00:00Z"}`,
		"agent.get": idleView,
	})
	out, _, code := r.run(asAgent, "team")
	if code != 0 || !strings.Contains(out, "ui          peer        IDLE ") {
		t.Errorf("team:\n%s", out)
	}
	out, _, code = r.run(asAgent, "task", "show", "T7")
	if code != 0 || !strings.Contains(out, "  holder ui   turn ui\n  ui now: IDLE ") {
		t.Errorf("task show:\n%s", out)
	}
	r = newRig(t)
	r.daemon(map[string]string{
		"task.get":  `{"id":9,"title":"Next","state":"queued","to":"ui","from":"one","priority":1,"created":"2026-10-01T10:00:00Z"}`,
		"agent.get": workingView,
	})
	if out, _, _ := r.run(asAgent, "task", "show", "T9"); !strings.Contains(out, "  ui now: on T7: RUNNING ") {
		t.Errorf("a queued task names the task its holder works on:\n%s", out)
	}
	r = newRig(t)
	r.daemon(map[string]string{
		"task.get":  `{"id":9,"title":"Next","state":"doing","to":"human","from":"one","priority":1,"created":"2026-10-01T10:00:00Z"}`,
		"agent.get": `error: no such agent`,
	})
	if out, _, code := r.run(asAgent, "task", "show", "T9"); code != 0 || strings.Contains(out, " now: ") {
		t.Errorf("a holder agent.get cannot read gets no line:\n%s", out)
	}
}

func TestAgentLinesSayWhatARunningSessionRunsOnAndWhenTheNewModelApplies(t *testing.T) {
	const at = "2026-10-01T10:25:00Z"
	mk := func(when string) obj {
		return view(t, `{"state":"idle","model":"fable","effort":"high","running":{"model":"opus","effort":"high","since":"`+at+`","switches":{"model":"`+when+`"}}}`)
	}
	clock := time.Unix(epoch(at), 0).Format("15:04")
	got := strings.Join(switchLines(mk("turn_end")), "\n")
	if want := "model fable (running opus since " + clock + "; switches when this turn ends, after its handoff note)"; got != want {
		t.Errorf("turn end: %q", got)
	}
	got = strings.Join(switchLines(mk("next_start")), "\n")
	if want := "model fable (running opus since " + clock + "; from its next fresh start)"; got != want {
		t.Errorf("next start: %q", got)
	}
	if got := switchLines(view(t, `{"model":"opus","running":{"model":"opus","effort":"high","switches":{}}}`)); len(got) != 0 {
		t.Errorf("equal: %q", got)
	}
}
