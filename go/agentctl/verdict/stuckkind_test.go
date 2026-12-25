package verdict

import (
	"testing"
	"time"
)

func TestRetryAfterDoublesFromAMinuteAndStopsAtAnHour(t *testing.T) {
	for tries, want := range map[int]time.Duration{-1: 0, 0: 0, 1: time.Minute, 2: 2 * time.Minute, 3: 4 * time.Minute, 7: time.Hour, 80: time.Hour} {
		if got := StuckStart.RetryAfter(tries); got != want {
			t.Errorf("RetryAfter(%d) = %v, want %v", tries, got, want)
		}
	}
	if got := StuckDialog.RetryAfter(3); got != 0 {
		t.Errorf("a stop a person ends has no retry on a clock: %v", got)
	}
}

func TestAStopNeedsAPersonAtItsThirdTryOrAtOnceForTheKindsOnlyAPersonEnds(t *testing.T) {
	for kind, want := range map[StuckKind][2]bool{StuckStart: {false, true}, StuckWake: {false, true}, StuckHandoff: {false, true},
		StuckDialog: {true, true}, StuckTrust: {true, true}, StuckLogin: {true, true}, StuckStuck: {true, true}} {
		if got := [2]bool{kind.Needed(MaxTries - 1), kind.Needed(MaxTries)}; got != want {
			t.Errorf("%s: %v, want %v", kind, got, want)
		}
	}
}
