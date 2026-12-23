package db

import "testing"

func TestASettingsRestartOwedHoldsWhatArrivesUntilItIsGivenUp(t *testing.T) {
	q := open(t)
	held := func() bool {
		t.Helper()
		h, err := RestartHeld(q, "a", Now())
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	owe := func(restart bool) {
		t.Helper()
		if err := SetSettingsOwed(q, "a", []string{"model"}, Now(), restart); err != nil {
			t.Fatal(err)
		}
	}
	const waitsForTurn, givenUp = true, false
	if held() {
		t.Fatal("held with nothing owed")
	}
	owe(givenUp)
	if held() {
		t.Fatal("settings owed until a fresh start hold nothing")
	}
	owe(waitsForTurn)
	if !held() {
		t.Fatal("a restart waiting for the turn to end held nothing")
	}
	if h, _ := RestartHeld(q, "a", Now()+10*NoteWaitStaleS); !h {
		t.Fatal("a long turn let messages through")
	}
	owe(givenUp) // cannot start, failed, or no session
	if held() {
		t.Fatal("a restart given up still holds")
	}
	owe(waitsForTurn)
	if err := SetSettingsOwed(q, "a", nil, 0, givenUp); err != nil { // applied
		t.Fatal(err)
	}
	if held() {
		t.Fatal("an applied restart still holds")
	}
}

const fresh = false // not a resumed conversation

func TestARestartOwedHoldsUntilTheNewSessionStartIsRecorded(t *testing.T) {
	q := open(t)
	if _, err := AddEvent(q, "a", "restart_owed", KV{K: "cause", V: "restart"}); err != nil {
		t.Fatal(err)
	}
	if h, _ := RestartHeld(q, "a", Now()); !h {
		t.Fatal("a session ending for a restart held nothing")
	}
	if h, _ := RestartHeld(q, "a", Now()+NoteWaitStaleS+5); h {
		t.Fatal("a restart that never started held past its ceiling")
	}
	if _, err := NoteSessionStart(q, "a", "restart", fresh, "sess-1", "", "", "", "", ""); err != nil {
		t.Fatal(err)
	}
	if h, _ := RestartHeld(q, "a", Now()+1); h {
		t.Fatal("held after the new session started")
	}
}
