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
		if got, err := AwaitsFirstPrompt(q, "a", "launch"); err != nil || got != want {
			t.Fatalf("%s: awaits %v, %v", when, got, err)
		}
	}
	check("never launched", waitsNot)
	add("SessionStart")
	add(SessionPreparedKind, KV{K: "prompted", V: false}, KV{K: "launch", V: "launch"})
	check("only the session before has started", waitsNot)
	if pending, err := HasUnpromptedLaunch(q, "a"); err != nil || !pending {
		t.Fatalf("prepared but not started: %v, %v", pending, err)
	}
	add("SessionStart")
	check("started", awaits)
	if got, err := AwaitsFirstPrompt(q, "a", "other"); err != nil || got {
		t.Fatalf("wrong launch: %v, %v", got, err)
	}
	add("UserPromptSubmit")
	check("prompted", waitsNot)
	add(SessionPreparedKind, KV{K: "prompted", V: true}, KV{K: "launch", V: "launch"})
	add("SessionStart")
	check("launched with a prompt whose hook has yet to come", waitsNot)
	add(SessionPreparedKind, KV{K: "prompted", V: false}, KV{K: "launch", V: "launch"})
	add("SessionStart")
	add("SessionEnd")
	check("ended", waitsNot)
}
