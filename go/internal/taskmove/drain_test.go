package taskmove

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func TestDrainClosesCopiesAndLetsGoBeforeFencing(t *testing.T) {
	var steps []string
	add := func(s string) { steps = append(steps, s) }
	picks := 0
	d := Drainer{
		Hold: func(Plan) bool { add("hold"); return true }, Unhold: func(Plan) { add("unhold") },
		Picking: func(string) bool { picks++; return picks == 1 }, Alive: func(string) bool { return true }, Idle: func(string) bool { return true },
		Gone:  func(Plan) (bool, error) { return true, nil },
		Close: func(string) (bool, string) { add("close"); return true, "" }, LetGo: func(string) (bool, string) { add("let go"); return true, "" },
		Fence: func(string) (func(), error) { add("fence"); return func() { add("unfence") }, nil }, Poll: time.Millisecond,
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func(hadSession bool) error {
		if !hadSession {
			t.Fatal("lost the closed session")
		}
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
		Alive: func(string) bool { return true }, Idle: func(string) bool { return true }, Close: func(string) (bool, string) { return true, "" },
		Gone: func(Plan) (bool, error) { return false, nil },
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func(bool) error { copied = true; return nil })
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
		Alive: func(string) bool { return true }, Idle: func(string) bool { return true },
		BeforeClose: func(Plan) error { return want },
		Close:       func(string) (bool, string) { closed = true; return true, "" },
	}
	release, err := d.Drain(Plan{Agent: "a1"}, func(bool) error { t.Fatal("copied"); return nil })
	if !errors.Is(err, want) || closed || release == nil {
		t.Fatalf("error %v, closed %v", err, closed)
	}
	release()
}

func TestOfflineDrainDoesNotCloseOrLetGo(t *testing.T) {
	var steps []string
	d := Drainer{
		Hold: func(Plan) bool { return true }, Unhold: func(Plan) {},
		Fence: func(string) (func(), error) { steps = append(steps, "fence"); return func() {}, nil },
	}
	release, err := d.Drain(Plan{Agent: "a1", SourceOffline: true}, func(hadSession bool) error { steps = append(steps, "copy"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	release()
	if !reflect.DeepEqual(steps, []string{"copy", "fence"}) {
		t.Fatalf("steps: %v", steps)
	}
}
