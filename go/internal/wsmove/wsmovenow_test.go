package wsmove

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// busyRig is rig with both agents alive and in a turn that never ends by itself: only an interrupt ends it.
type busyRig struct {
	*rigged
	mu     sync.Mutex
	inTurn map[string]bool
	asked  map[string]bool
	stages []string // the stage and progress the record said at each interrupt
	log    []string
}

func busy(t *testing.T) *busyRig {
	r := &busyRig{rigged: rig(t), inTurn: map[string]bool{"a1": true, "a2": true}, asked: map[string]bool{}}
	r.sessions["a2"].alive = true
	base, _ := r.m.Sessions()
	base.Idle = func(a string) bool { r.mu.Lock(); defer r.mu.Unlock(); return !r.inTurn[a] }
	base.Note = func(a string) bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		first := !r.asked[a]
		r.asked[a] = true
		if first {
			r.log = append(r.log, "note "+a)
		}
		return first
	}
	base.Wake = func(a string) (bool, string) {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.log = append(r.log, "wake "+a)
		return true, ""
	}
	r.m.Sessions = func() (Sessions, bool) { return base, true }
	return r
}

// interrupt ends agent's turn, as the call that told the move does, and notes the record's stage and progress as it stood.
func (r *busyRig) interrupt(a string) error {
	row, _, _ := actions.RunningFor(r.m.DB, kind, actor.Key(actor.Workspace, 1))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.inTurn[a] = false
	r.stages = append(r.stages, row.Stage)
	r.log = append(r.log, "interrupt "+a)
	return nil
}

func (r *busyRig) start(t *testing.T) chan error {
	t.Helper()
	done := make(chan error, 1)
	go func() { _, err := r.m.Move("shop", "r1"); done <- err }()
	waitFor(t, "the move to wait", func() bool { v, ok := r.m.board().Get(1); return ok && v.Stage == movestate.Wait })
	return done
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func (r *busyRig) saw(entry string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, l := range r.log {
		if l == entry {
			return true
		}
	}
	return false
}

func TestMoveNowStopsTheBusyTurnsAsksTheNotesAndTheMoveReachesPlace(t *testing.T) {
	r := busy(t)
	done := r.start(t)
	if err := r.m.MoveNow("shop", r.interrupt); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if r.machineOf(t) != "r1" || !r.mini.did("pack") || !r.air.did("unpacked") {
		t.Fatalf("the move did not reach place: machine %s", r.machineOf(t))
	}
	for _, a := range []string{"a1", "a2"} {
		if !r.saw("interrupt "+a) || !r.saw("note "+a) || !r.sessions[a].closed || !r.sessions[a].letGo {
			t.Fatalf("%s: log %v, session %+v", a, r.log, r.sessions[a])
		}
	}
	for _, stage := range r.stages {
		if stage != movestate.Stop {
			t.Fatalf("the record said %q while the turns were stopped: %v", stage, r.stages)
		}
	}
	if r.saw("wake a1") || r.saw("wake a2") {
		t.Fatalf("a move that committed woke its agents: %v", r.log)
	}
	row := lastMove(t, r.m, 1)
	if !factsOf(row).Now {
		t.Fatalf("the record does not keep that Move now was asked: %+v", row.Facts)
	}
}

func TestMoveNowThenCancelStartsTheAgentsItClosedAgainOnTheSource(t *testing.T) {
	r := busy(t)
	base, _ := r.m.Sessions() // a2 is closed but not let go yet when the move is cancelled
	letGo := base.LetGo
	base.LetGo = func(a string) (bool, string) {
		if a == "a2" {
			return false, "its terminal stays"
		}
		return letGo(a)
	}
	r.m.Sessions = func() (Sessions, bool) { return base, true }
	done := r.start(t)
	if err := r.m.MoveNow("shop", r.interrupt); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both to be closed", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		return r.sessions["a1"].letGo && r.sessions["a2"].closed
	})
	// the record takes a count once a second at most
	waitFor(t, "a1 to be counted", func() bool { p := lastMove(t, r.m, 1).Progress; return p != nil && p.Done == 1 })
	row := lastMove(t, r.m, 1)
	if row.Stage != movestate.Stop || !row.Cancellable || row.Progress.Of != 2 {
		t.Fatalf("while it stops its agents the record says %+v", row.Listed())
	}
	if err := r.m.Cancel("shop"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "was cancelled") {
		t.Fatalf("move answered %v", err)
	}
	if !r.saw("wake a1") || !r.saw("wake a2") || r.machineOf(t) != "m0" || r.mini.did("pack") || len(r.held) != 0 {
		t.Fatalf("the project moved, or a closed agent was left closed: %v", r.log)
	}
	if got := lastMove(t, r.m, 1); got.State != actions.Cancelled {
		t.Fatalf("the record %+v", got)
	}
}

func TestMoveNowWithNoMoveRunningOrOnePastTheWaitIsRefusedOrSettled(t *testing.T) {
	r := busy(t)
	err := r.m.MoveNow("shop", r.interrupt)
	var refusal *rpc.Error
	if !errors.As(err, &refusal) || refusal.Data["gate"] != "state" || !strings.Contains(refusal.Message, "not moving") {
		t.Fatalf("a move not running: %v", err)
	}
	done := r.start(t)
	if err := r.m.MoveNow("shop", r.interrupt); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the stop stage", func() bool { return lastMove(t, r.m, 1).Stage != movestate.Wait })
	var settled *rpc.Error
	if again := r.m.MoveNow("shop", r.interrupt); !errors.As(again, &settled) || settled.Data["gate"] != "settled" {
		t.Fatalf("a second Move now: %v", again)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
