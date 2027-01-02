package main

import (
	"slices"
	"strings"
	"testing"
)

// hl agent --log prints a line each with its local time, a repeat with its count, and sends --since as seconds.
func TestAgentLogPrintsTheLinesWithLocalTimes(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"agent.log": `{"lines":[{"at":"2026-10-01T10:00:00Z","text":"session started (startup)"},
		{"at":"2026-10-01T11:00:00Z","text":"not started: Mini is offline","times":3,"first":"2026-10-01T10:30:00Z"}],"more":true}`})
	zoned := append(slices.Clone(asAgent), "TZ=Asia/Seoul")
	out, errs, code := r.run(zoned, "agent", "ui", "--log", "--since", "2h")
	want := "(older lines are left out)\n10-01 19:00  session started (startup)\n" +
		"10-01 20:00  not started: Mini is offline   (3 times since 10-01 19:30)\n"
	if code != 0 || errs != "" || out != want {
		t.Errorf("%d %q\n%s", code, errs, out)
	}
	if got := strings.Join(sent(calls()), "\n"); !strings.Contains(got, `agent.log {"agent":"ui","since":7200}`) {
		t.Errorf("calls %s", got)
	}
	for _, args := range [][]string{{"agent", "ui", "--since", "2h"}, {"agent", "ui", "--log", "--since", "soon"}} {
		if _, _, code := r.run(asAgent, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
