package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestADashReadsStdinForANoteAReasonAndASay(t *testing.T) {
	r := newRig(t)
	ok := `{"accepted":true,"said":"ok"}`
	calls := r.daemon(map[string]string{"task.comment.add": ok, "task.turn.pop": ok, "task.reopen": ok, "task.release": ok,
		"task.discard": ok, "task.new": `{"accepted":true,"said":"opened","task":4}`})
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"task", "note", "T3", "-"}, `"text":"piped"`},
		{[]string{"task", "pass", "T3", "-"}, `"note":"piped"`},
		{[]string{"task", "back", "T3", "-"}, `"note":"piped"`},
		{[]string{"task", "reopen", "T3", "-"}, `"note":"piped"`},
		{[]string{"task", "release", "T3", "-"}, `"reason":"piped"`},
		{[]string{"task", "discard", "T3", "-"}, `"reason":"piped"`},
		{[]string{"task", "discard", "T3", "T4", "--why", "-"}, `"reason":"piped"`},
		{[]string{"task", "new", "--assign", "b.two", "title", "--say", "-"}, `"say":"piped"`},
	}
	for i, c := range cases {
		out, errs, code := r.runIn("piped", asAgent, c.args...)
		got := sent(calls())
		if code != 0 || len(got) != i+1 || !strings.Contains(got[i], c.want) {
			t.Fatalf("%v: exit %d, out %q, err %q, calls %v", c.args, code, out, errs, got)
		}
	}
	before := sent(calls())
	if out, _, code := r.runIn("", asAgent, "task", "note", "T3", "-"); code != 1 || !strings.Contains(out, "stdin (-) was empty") {
		t.Errorf("empty stdin: %q %d", out, code)
	}
	if got := sent(calls()); !reflect.DeepEqual(got, before) {
		t.Errorf("an empty note was sent: %v", got)
	}
}

func TestSayWithTheTargetForgottenIsRefusedBeforeStdinIsRead(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(nil)
	// stdin holds a body, so only a refusal that comes before reading it sends nothing.
	out, _, code := r.runIn("piped", asAgent, "say", "PONG. Done: nothing")
	if code != 1 || !strings.HasPrefix(out, "say needs a target before the text") {
		t.Errorf("%q %d", out, code)
	}
	if got := calls(); len(got) != 0 {
		t.Fatalf("calls %v", got)
	}
}
