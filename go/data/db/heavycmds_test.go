package db

import (
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

// A heavy run learns a command in its workspace only; cheap runs of a command never learned keep nothing; a heavy run between cheap
// ones starts the count again, and the third cheap run in a row forgets it.
func TestACommandIsLearnedHeavyAndForgottenAfterThreeCheapRuns(t *testing.T) {
	q := storetest.Open(t)
	const heavy, cheap = true, false
	now := time.Now()
	note := func(ws int64, cmd string, heavy bool) {
		t.Helper()
		if err := NoteCommandCost(q, ws, cmd, heavy, now.Unix()); err != nil {
			t.Fatal(err)
		}
	}
	has := func(ws int64, cmd string) bool {
		t.Helper()
		got, err := HeavyCommands(q, ws, now)
		if err != nil {
			t.Fatal(err)
		}
		return slices.Contains(got, cmd)
	}
	note(1, "ls", cheap)
	note(1, "gen.py", heavy)
	if !has(1, "gen.py") || has(2, "gen.py") || has(1, "ls") {
		t.Fatal("learned in the wrong place")
	}
	note(1, "gen.py", cheap)
	note(1, "gen.py", cheap)
	note(1, "gen.py", heavy)
	note(1, "gen.py", cheap)
	note(1, "gen.py", cheap)
	if !has(1, "gen.py") {
		t.Fatal("forgotten though a heavy run came between")
	}
	note(1, "gen.py", cheap)
	if has(1, "gen.py") {
		t.Fatal("kept after three cheap runs in a row")
	}
	note(1, "gen.py", heavy)
	if got, _ := HeavyCommands(q, 1, now.Add(ForgetIdle+time.Second)); len(got) != 0 {
		t.Fatalf("kept with no heavy run here for %v: %v", ForgetIdle, got)
	}
}
