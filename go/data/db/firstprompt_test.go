package db

import "testing"

const awaits, waitsNot = true, false

func TestASessionLaunchedWithoutAPromptAwaitsItsFirst(t *testing.T) {
	q := open(t)
	add := func(kind string, extra ...KV) {
		t.Helper()
		if _, err := AddEvent(q, "a", kind, extra...); err != nil {
			t.Fatal(err)
		}
	}
	check := func(when string, want bool) {
		t.Helper()
		if got, err := AwaitsFirstPrompt(q, "a"); err != nil || got != want {
			t.Fatalf("%s: awaits %v, %v", when, got, err)
		}
	}
	check("never launched", waitsNot)
	add("SessionStart")
	add(SessionPreparedKind, KV{K: "prompted", V: false})
	check("only the session before has started", waitsNot)
	add("SessionStart")
	check("started", awaits)
	add("UserPromptSubmit")
	check("prompted", waitsNot)
	add(SessionPreparedKind, KV{K: "prompted", V: true})
	add("SessionStart")
	check("launched with a prompt whose hook has yet to come", waitsNot)
	add(SessionPreparedKind, KV{K: "prompted", V: false})
	add("SessionStart")
	add("SessionEnd")
	check("ended", waitsNot)
}
