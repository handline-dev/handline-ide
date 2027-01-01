package taskmove

import (
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestDrainWaitsForTerminalBeforeCopy(t *testing.T) {
	locked := make(chan struct{}, 1)
	copied := make(chan struct{})
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		TakeTerminal: func(string) (func(), bool) {
			select {
			case <-locked:
				return func() { locked <- struct{}{} }, true
			default:
				return nil, false
			}
		},
		Fence: func(string) (func(), error) { return func() {}, nil }, Poll: time.Millisecond,
	}
	finished := make(chan func())
	go func() {
		release, err := d.Drain(Plan{Agent: "a1", SourceOffline: true}, func() error { close(copied); return nil })
		if err != nil {
			t.Error(err)
		}
		finished <- release
	}()
	select {
	case <-copied:
		t.Fatal("copied while terminal held")
	case <-time.After(20 * time.Millisecond):
	}
	locked <- struct{}{}
	<-copied
	release := <-finished
	select {
	case <-locked:
		t.Fatal("terminal released before commit")
	default:
	}
	release()
	select {
	case <-locked:
	default:
		t.Fatal("terminal still held")
	}
}

func TestDrainRefusesWhenTerminalStaysHeld(t *testing.T) {
	unheld := false
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) { unheld = true },
		TakeTerminal: func(string) (func(), bool) { return nil, false },
		Wait:         10 * time.Millisecond, Poll: time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1", SourceOffline: true}, func() error { t.Fatal("copied"); return nil })
	if err == nil || err.Error() != "the agent is starting; move it again in a moment" {
		t.Fatalf("error: %v", err)
	}
	release()
	if !unheld {
		t.Fatal("hold was not lifted")
	}
}

func TestDrainReleasesTerminalAfterFailedCopy(t *testing.T) {
	locked := false
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		TakeTerminal: func(string) (func(), bool) { locked = true; return func() { locked = false }, true },
	}
	release, err := d.Drain(Plan{Agent: "a1", SourceOffline: true}, func() error {
		if !locked {
			t.Fatal("copy without terminal lock")
		}
		return errors.New("copy failed")
	})
	if err == nil || !locked {
		t.Fatalf("error %v, locked %v", err, locked)
	}
	release()
	if locked {
		t.Fatal("terminal still locked")
	}
}

func TestDrainClosesSessionThatOpenedWhileWaitingForTerminal(t *testing.T) {
	available := make(chan struct{}, 1)
	started := make(chan struct{})
	copied := make(chan struct{})
	var session atomic.Bool
	locked := false
	d := Drainer{
		Hold: func(Plan) bool { close(started); return true }, Unhold: func(Plan) {},
		Picking: func(string) bool { return false }, Alive: func(string) bool { return session.Load() }, Idle: func(string) bool { return true },
		TakeTerminal: func(string) (func(), bool) {
			select {
			case <-available:
				locked = true
				return func() { locked = false; available <- struct{}{} }, true
			default:
				return nil, false
			}
		},
		Close: func(string) error {
			if locked {
				t.Error("close holds terminal")
			}
			session.Store(false)
			return nil
		},
		Gone: func(Plan) (bool, error) { return true, nil },
		LetGo: func(string) (bool, string) {
			if !locked {
				t.Error("let go without lock")
			}
			return true, ""
		},
		Fence: func(string) (func(), error) {
			if !locked {
				t.Error("fence without lock")
			}
			return func() {}, nil
		}, Poll: time.Millisecond,
	}
	finished := make(chan func())
	go func() {
		release, err := d.Drain(Plan{Agent: "a1"}, func() error {
			if !locked || session.Load() {
				t.Error("copied before close or without lock")
			}
			close(copied)
			return nil
		})
		if err != nil {
			t.Error(err)
		}
		finished <- release
	}()
	<-started
	session.Store(true)
	available <- struct{}{}
	<-copied
	release := <-finished
	release()
}

func TestDrainClosesCopiesAndLetsGoBeforeFencing(t *testing.T) {
	var steps []string
	add := func(s string) { steps = append(steps, s) }
	picks := 0
	d := Drainer{
		Hold: func(Plan) bool { add("hold"); return true }, Unhold: func(Plan) { add("unhold") },
		TakeTerminal: freeTerminal,
		Picking:      func(string) bool { picks++; return picks == 1 }, Alive: func(string) bool { return true }, Idle: func(string) bool { return true },
		Gone:  func(Plan) (bool, error) { return true, nil },
		Close: func(string) error { add("close"); return nil }, LetGo: func(string) (bool, string) { add("let go"); return true, "" },
		Fence: func(string) (func(), error) { add("fence"); return func() { add("unfence") }, nil }, Poll: time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error {
		add("copy")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	release()
	want := []string{"hold", "close", "copy", "let go", "fence", "unfence", "unhold"}
	if !reflect.DeepEqual(steps, want) || picks < 2 {
		t.Fatalf("steps %v, picks %d", steps, picks)
	}
}

func TestDrainRefusesALocalStrayBeforeCopy(t *testing.T) {
	copied := false
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {}, Picking: func(string) bool { return false },
		TakeTerminal: freeTerminal,
		Alive:        func(string) bool { return true }, Idle: func(string) bool { return true }, Close: func(string) error { return nil },
		Gone: func(Plan) (bool, error) { return false, nil },
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { copied = true; return nil })
	if !errors.Is(err, ErrStray) || copied || release == nil {
		t.Fatalf("stray: copied %v, error %v", copied, err)
	}
	release()
}

func TestDrainKeepsSessionWhenItsSourceCannotBeCopied(t *testing.T) {
	want := errors.New("no reported folder")
	closed := false
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {}, Picking: func(string) bool { return false },
		TakeTerminal: freeTerminal,
		Alive:        func(string) bool { return true }, Idle: func(string) bool { return true },
		BeforeClose: func(Plan) error { return want },
		Close:       func(string) error { closed = true; return nil },
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { t.Fatal("copied"); return nil })
	if !errors.Is(err, want) || closed || release == nil {
		t.Fatalf("error %v, closed %v", err, closed)
	}
	release()
}

func TestOfflineDrainDoesNotCloseOrLetGo(t *testing.T) {
	var steps []string
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		TakeTerminal: freeTerminal,
		Fence:        func(string) (func(), error) { steps = append(steps, "fence"); return func() {}, nil },
	}
	release, err := d.Drain(Plan{Agent: "a1", SourceOffline: true}, func() error { steps = append(steps, "copy"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	release()
	if !reflect.DeepEqual(steps, []string{"copy", "fence"}) {
		t.Fatalf("steps: %v", steps)
	}
}

func freeTerminal(string) (func(), bool) { return func() {}, true }

// A move told Now presses Esc on the turn, asks for the handoff note once the agent is at its prompt, waits for it, and only then goes on.
func TestDrainNowStopsTheTurnAndWaitsForTheNote(t *testing.T) {
	var busy atomic.Bool
	busy.Store(true)
	var pressed, asks atomic.Int64
	var stages []string
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true }, Idle: func(string) bool { return !busy.Load() },
		TakeTerminal: func(string) (func(), bool) { return func() {}, true },
		Close:        func(string) error { return nil },
		Gone:         func(Plan) (bool, error) { return true, nil }, LetGo: func(string) (bool, string) { return true, "" },
		Fence: func(string) (func(), error) { return func() {}, nil },
		Control: func(Plan) Control {
			return Control{Now: true, Interrupt: func(string) error { pressed.Add(1); busy.Store(false); return nil }}
		},
		Note:   func(string) bool { return asks.Add(1) <= 3 }, // the note is in after the third look
		Staged: func(_ Plan, stage string) { stages = append(stages, stage) },
		Poll:   time.Millisecond, Pause: time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error {
		if pressed.Load() != 1 || asks.Load() < 4 {
			t.Fatalf("copied before the turn was stopped and the note was in: pressed %d, asked %d", pressed.Load(), asks.Load())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	release()
	if !reflect.DeepEqual(stages, []string{"handoff"}) {
		t.Fatalf("stages %v", stages)
	}
}

// A handoff note that never arrives is waited for HandoffWait, and then the move goes on and says so.
func TestDrainNowGoesOnWithoutANoteThatNeverArrives(t *testing.T) {
	var missed bool
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true }, Idle: func(string) bool { return true },
		TakeTerminal: func(string) (func(), bool) { return func() {}, true },
		Close:        func(string) error { return nil },
		Gone:         func(Plan) (bool, error) { return true, nil }, LetGo: func(string) (bool, string) { return true, "" },
		Fence:   func(string) (func(), error) { return func() {}, nil },
		Control: func(Plan) Control { return Control{Now: true} },
		Note:    func(string) bool { return true },
		NoNote:  func(Plan) { missed = true },
		Poll:    time.Millisecond, HandoffWait: 20 * time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { return nil })
	if err != nil || !missed {
		t.Fatalf("missed %v, error %v", missed, err)
	}
	release()
}

// A cancel found while waiting for the turn ends the drain and lets the hold go.
func TestDrainEndsWhenTheMoveIsCancelled(t *testing.T) {
	unheld := false
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) { unheld = true },
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true }, Idle: func(string) bool { return false },
		Control: func(Plan) Control { return Control{Cancelled: true} },
		Poll:    time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { t.Fatal("copied"); return nil })
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("error %v", err)
	}
	release()
	if !unheld {
		t.Fatal("hold was not lifted")
	}
}

// A turn started by the handoff ask that never ends is given up on after HandoffWait: the move stops it and goes on without the note.
func TestDrainNowGivesUpOnANoteTurnThatNeverEnds(t *testing.T) {
	var busy atomic.Bool
	var missed, pressed atomic.Bool
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true }, Idle: func(string) bool { return !busy.Load() },
		TakeTerminal: func(string) (func(), bool) { return func() {}, true },
		Close:        func(string) error { return nil },
		Gone:         func(Plan) (bool, error) { return true, nil }, LetGo: func(string) (bool, string) { return true, "" },
		Fence: func(string) (func(), error) { return func() {}, nil },
		Control: func(Plan) Control {
			return Control{Now: true, Interrupt: func(string) error { pressed.Store(true); busy.Store(false); return nil }}
		},
		Note:   func(string) bool { busy.Store(true); return true }, // the ask starts a turn that does not end by itself
		NoNote: func(Plan) { missed.Store(true) },
		Poll:   time.Millisecond, Pause: time.Millisecond, HandoffWait: 20 * time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { return nil })
	if err != nil || !missed.Load() || !pressed.Load() {
		t.Fatalf("missed %v, pressed %v, error %v", missed.Load(), pressed.Load(), err)
	}
	release()
}

func TestDrainStopsWhileHandoffTurnIsBusy(t *testing.T) {
	var busy, stopped atomic.Bool
	d := Drainer{
		Picking: func(string) bool { return false },
		Alive:   func(string) bool { return true },
		Idle:    func(string) bool { return !busy.Load() },
		Control: func(Plan) Control { return Control{Now: true} },
		Note:    func(string) bool { busy.Store(true); stopped.Store(true); return true },
		Stopped: stopped.Load, Poll: time.Millisecond, HandoffWait: time.Hour,
	}
	var note noteState
	err := d.waitForTurn(Plan{Agent: "a1"}, time.Millisecond, func() bool { return stopped.Load() }, func() bool { return false }, &note)
	if err == nil || err.Error() != "the daemon is stopping" {
		t.Fatalf("busy handoff on shutdown: %v", err)
	}
}

// A Move now said after the wait looked, just before the move passes, is not lost: the wait goes on, asks for the note, and only then passes.
func TestDrainTakesAMoveNowSaidJustBeforePassing(t *testing.T) {
	var said, asked atomic.Bool
	var passes int
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		Picking: func(string) bool { return false }, Alive: func(string) bool { return true }, Idle: func(string) bool { return true },
		TakeTerminal: func(string) (func(), bool) { return func() {}, true },
		Close:        func(string) error { return nil },
		Gone:         func(Plan) (bool, error) { return true, nil }, LetGo: func(string) (bool, string) { return true, "" },
		Fence:   func(string) (func(), error) { return func() {}, nil },
		Control: func(Plan) Control { return Control{Now: said.Load()} },
		Note:    func(string) bool { asked.Store(true); return false },
		Passed: func(_ Plan, handedOff bool) error {
			passes++
			if passes == 1 { // Move now is said between the wait's look and this
				said.Store(true)
				return ErrNowLate
			}
			if !handedOff || !asked.Load() {
				t.Fatalf("passed without the handoff: handed off %v, asked %v", handedOff, asked.Load())
			}
			return nil
		},
		Poll: time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func() error { return nil })
	if err != nil || passes != 2 {
		t.Fatalf("passes %d, error %v", passes, err)
	}
	release()
}
