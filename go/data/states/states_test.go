package states

import (
	"testing"
)

func TestEveryWritableStateHasAWaker(t *testing.T) {
	for _, s := range []string{Idle, Queued, Running, Handoff, Degraded, Parked, Stalled} {
		if Waker[s] == "" {
			t.Errorf("%s has no way back", s)
		}
	}
}
