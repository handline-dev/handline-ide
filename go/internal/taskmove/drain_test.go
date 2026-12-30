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
		Close: func(string) (bool, string) {
			if locked {
				t.Error("close holds terminal")
			}
			session.Store(false)
			return true, ""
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
		Close: func(string) (bool, string) { add("close"); return true, "" }, LetGo: func(string) (bool, string) { add("let go"); return true, "" },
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
		Alive:        func(string) bool { return true }, Idle: func(string) bool { return true }, Close: func(string) (bool, string) { return true, "" },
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
		Close:       func(string) (bool, string) { closed = true; return true, "" },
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
