package main

import (
	"slices"
	"strings"
	"testing"
)

// hl agent ends with its device (with the recorded one when they differ), what its account has left, and every task that waits for
// it, in the words hl team prints for the first.
func TestAgentShowsItsDeviceItsLimitsAndItsQueueAsTeamSaysIt(t *testing.T) {
	r := newRig(t)
	rows := `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui","started":true,"has_repo":true,"has_terminal":true,"state":"idle",
		"status":{"state":"idle","reason":"none","text":"idle"},"session_on":"mini","recorded_on":"air",
		"task_waits":[{"task":9,"words":"behind T7"},{"task":8,"words":"on T3"}]}]}`
	answers := map[string]string{
		"agent.get":   strings.Replace(idleView, `"state":"idle"`, `"key":"a2","account":"c1","state":"idle"`, 1),
		"agents.list": rows,
		"team.get":    `{"agents":[{"key":"a1","name":"one"},{"key":"a2","name":"ui"}]}`,
		"whoami":      `{"caller":{"kind":"agent","name":"a1"}}`,
		"node.status": `{"nodes":[{"id":"mini","name":"Mac mini"},{"id":"air","name":"MacBook Air"}]}`,
		"accounts.list": `{"accounts":[{"name":"c2","windows":[{"window":"5h","pct":1}]},{"name":"c1","windows":[
			{"window":"5h","pct":40,"effective":43,"reset":4102444800},{"window":"7d","pct":null,"effective":null,"reset":4102790400},{"window":"30d","pct":99,"effective":null,"reset":1000},{"window":"?","pct":null,"effective":null,"reset":null}]}]}`,
	}
	calls := r.daemon(answers)
	zoned := append(slices.Clone(asAgent), "TZ=Asia/Seoul")
	out, errs, code := r.run(zoned, "agent", "ui")
	want := "device  Mac mini   (recorded on MacBook Air)\n" +
		"account  5h 57% left, resets 01-01 09:00 · 7d not read, resets 01-05 09:00 · 30d not read\n" +
		"queue  T9 waits: behind T7\n       T8 waits: on T3\n"
	if code != 0 || errs != "" || !strings.HasSuffix(out, want) {
		t.Errorf("%d %q\n%s", code, errs, out)
	}
	if got := strings.Join(sent(calls()), "\n"); !strings.Contains(got, `agents.list {"status":true}`) || !strings.Contains(got, `accounts.list {"usage":true}`) {
		t.Errorf("calls %s", got)
	}
	team, _, _ := r.run(asAgent, "team")
	if !strings.Contains(team, " · T9 waits: behind T7 (+1 more)") {
		t.Errorf("team:\n%s", team)
	}
}
