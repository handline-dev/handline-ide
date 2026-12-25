package compose

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/scheduler/tick"
)

// A wake that takes long does not hold the tick: the call returns pending, a second call does not start another wake, and a failure
// is told by the call that follows it.
func TestTickWakeDoesNotHoldTheTick(t *testing.T) {
	release := make(chan struct{})
	var started atomic.Int32
	l := &tickLifecycle{wait: 20 * time.Millisecond, wake: func(string) (bool, string, error) {
		started.Add(1)
		<-release
		return false, "no session took the prompt", nil
	}}
	begun := time.Now()
	ok, why := l.WakeAgent(nil, "a")
	if ok || why != tick.WakePending || time.Since(begun) > 2*time.Second {
		t.Fatalf("slow wake: ok=%v why=%q after %v", ok, why, time.Since(begun))
	}
	if ok, why = l.WakeAgent(nil, "a"); ok || why != tick.WakePending || started.Load() != 1 {
		t.Fatalf("second call: ok=%v why=%q started=%d", ok, why, started.Load())
	}
	close(release)
	deadline := time.Now().Add(2 * time.Second)
	for {
		ok, why = l.WakeAgent(nil, "a")
		if why != tick.WakePending || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ok || why != "no session took the prompt" {
		t.Fatalf("failure not told: ok=%v why=%q", ok, why)
	}
}

func TestTickWakeFastSuccessIsSynchronous(t *testing.T) {
	l := &tickLifecycle{wake: func(string) (bool, string, error) { return true, "", nil }}
	if ok, why := l.WakeAgent(nil, "a"); !ok || why != "" {
		t.Fatalf("ok=%v why=%q", ok, why)
	}
}
