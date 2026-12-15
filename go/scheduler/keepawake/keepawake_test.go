package keepawake

import (
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
)

func TestModeOfReadsOffForAnythingUnknown(t *testing.T) {
	for cfg, want := range map[string]string{"on": On, "working": Working, "off": Off, "always": Off, "": Off} {
		if got := ModeOf(usage.Config{Key: cfg}); got != want {
			t.Errorf("%q: %s, want %s", cfg, got, want)
		}
	}
	if ModeOf(usage.Config{}) != Off || ModeOf(usage.Config{Key: true}) != Off {
		t.Error("unset or not text is off")
	}
}

func TestTheLockIsHeldPerModeAndReleasedWhenNoLongerWanted(t *testing.T) {
	held, released := 0, 0
	h := &Holder{Start: func() (*Lock, error) {
		held++
		return &Lock{Release: func() { released++ }, Alive: func() bool { return true }}, nil
	}}
	h.Sync(Off, true)
	h.Sync(Working, false)
	if held != 0 || holding(h) {
		t.Fatal("off, or working with no agent mid-turn, holds nothing")
	}
	h.Sync(Working, true)
	h.Sync(Working, true)
	if held != 1 || !holding(h) {
		t.Fatalf("held once while an agent works: %d", held)
	}
	h.Sync(Working, false)
	if released != 1 || holding(h) {
		t.Fatal("released when the last agent stops")
	}
	h.Sync(On, false)
	if held != 2 || !holding(h) {
		t.Fatal("on holds with nothing running")
	}
	h.Sync(Off, false)
	if released != 2 {
		t.Fatal("off releases")
	}
}

func TestAStartThatFailsIsTriedAgainOnlyAfterTheModeChanges(t *testing.T) {
	tries := 0
	h := &Holder{Start: func() (*Lock, error) { tries++; return nil, errNo }}
	for range 3 {
		h.Sync(On, false)
	}
	if tries != 1 {
		t.Fatalf("tried %d times", tries)
	}
	h.Sync(Off, false)
	h.Sync(On, false)
	if tries != 2 {
		t.Fatalf("tried again after off: %d", tries)
	}
}

type noErr string

func (e noErr) Error() string { return string(e) }

const errNo = noErr("no caffeinate")

func TestALockWhoseProcessDiedIsTakenAgain(t *testing.T) {
	alive, held := true, 0
	h := &Holder{Start: func() (*Lock, error) {
		held++
		return &Lock{Release: func() {}, Alive: func() bool { return alive }}, nil
	}}
	h.Sync(On, false)
	alive = false
	if holding(h) {
		t.Fatal("a dead lock is not held")
	}
	alive = true
	h.Sync(On, false)
	alive = false
	h.Sync(On, false)
	if held != 2 {
		t.Fatalf("started %d times", held)
	}
}

// State says since when the lock now held was taken, and nothing once it is released.
func TestStateSaysSinceWhenTheLockIsHeld(t *testing.T) {
	h := &Holder{Start: func() (*Lock, error) { return &Lock{Release: func() {}, Alive: func() bool { return true }}, nil }}
	before := time.Now()
	h.Sync(On, false)
	if held, since := h.State(); !held || since.Before(before) {
		t.Fatalf("%v %v", held, since)
	}
	h.Sync(Off, false)
	if held, since := h.State(); held || !since.IsZero() {
		t.Fatalf("%v %v", held, since)
	}
}

// A stop while held leaves a bridge for the next daemon and keeps its own lock to the process end, so no gap opens between the two; a stop
// while not held leaves nothing.
func TestHandOverBridgesOnlyAHeldLock(t *testing.T) {
	alive, released := true, 0
	var bridged []time.Duration
	h := &Holder{
		Start: func() (*Lock, error) {
			return &Lock{Release: func() { released++ }, Alive: func() bool { return alive }}, nil
		},
		Bridge: func(d time.Duration) error { bridged = append(bridged, d); return nil },
	}
	h.HandOver(Bridged)
	if len(bridged) != 0 {
		t.Fatal("nothing held, nothing bridged")
	}
	h.Sync(On, NoneWorking)
	h.HandOver(Bridged)
	if len(bridged) != 1 || bridged[0] != Bridged || released != 0 || holding(h) {
		t.Fatalf("bridged %v, released %d", bridged, released)
	}
	h.Sync(On, NoneWorking)
	alive = false
	h.HandOver(Bridged)
	if len(bridged) != 1 {
		t.Fatal("a lock whose process died is not bridged")
	}
}

func holding(h *Holder) bool {
	held, _ := h.State()
	return held
}
