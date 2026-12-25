// Package movestate is what a workspace move under way on this machine says of itself: its stage, when the stage began and its counts.
// It is kept in memory only: a daemon that restarts ends the move, and nothing about it is stored.
package movestate

import (
	"slices"
	"sync"
	"time"
)

// The stages of a move, in order; a stage that has nothing to do (no folder with a remote to clone) is left out.
const (
	Wait  = "wait"  // its agents' turns end; done of total agents let go, Waiting names those still in a turn
	Stop  = "stop"  // the owner said Move now: the turns still running are stopped and handoff notes written; counted as Wait
	Clone = "clone" // the target clones each folder from its remote; folders cloned of folders to clone
	Send  = "send"  // what the remote lacks goes over the link: bytes carried of bytes to carry (total is 0 until known)
	Place = "place" // the target puts what arrived in place; worktrees made of worktrees to make
)

// Spacing is how often a count that only grew moves Generation: a feed reading it is told of a stage at once and of a count once a second.
const Spacing = time.Second

// View is a move as a client reads it.
type View struct {
	To      string // the node id of the machine it moves to
	Stage   string
	Since   time.Time
	Done    int64
	Total   int64
	Waiting []string
}

type entry struct {
	View
	bumped time.Time
	dirty  bool // a count changed since the generation last moved
	// cancelled is a Cancel asked before the move committed.
	cancelled bool
	left      bool // the move has committed: it can no longer be cancelled
}

// Board holds the moves under way by workspace id. The zero value is ready.
type Board struct {
	mu  sync.Mutex
	m   map[int64]*entry
	gen int64
	// Clock is the time throttling reads; nil is time.Now.
	Clock func() time.Time
}

func (b *Board) now() time.Time {
	if b.Clock != nil {
		return b.Clock()
	}
	return time.Now()
}

// Default is the board of this process's daemon: the mover writes it and the workspace reads read it.
var Default = &Board{}

// Begin starts a move of workspace ws to machine to in stage Wait; false when one is under way already.
func (b *Board) Begin(ws int64, to string, now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m[ws] != nil {
		return false
	}
	if b.m == nil {
		b.m = map[int64]*entry{}
	}
	b.m[ws] = &entry{View: View{To: to, Stage: Wait, Since: now}, bumped: b.now()}
	b.gen++
	return true
}

// End ends ws's move.
func (b *Board) End(ws int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m[ws] != nil {
		delete(b.m, ws)
		b.gen++
	}
}

// Stage moves ws's move to stage with its counts at zero.
func (b *Board) Stage(ws int64, stage string, now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.m[ws]; e != nil {
		e.View = View{To: e.To, Stage: stage, Since: now}
		e.bumped, e.dirty = b.now(), false
		b.gen++
	}
}

// ask runs f on ws's move under the lock; false when there is none.
func (b *Board) ask(ws int64, f func(e *entry) bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.m[ws]
	return e != nil && f(e)
}

// Cancel asks ws's move to stop, at whatever stage it is in; true unless the move has reached its commit (Leave), after which it is
// done and cannot be undone.
func (b *Board) Cancel(ws int64) bool {
	return b.ask(ws, func(e *entry) bool {
		e.cancelled = !e.left
		return e.cancelled
	})
}

// Cancelled says whether ws's move was cancelled.
func (b *Board) Cancelled(ws int64) bool {
	return b.ask(ws, func(e *entry) bool { return e.cancelled })
}

// Leave says ws's move has all it needs and commits; false when it was cancelled first. A Cancel and a Leave cannot both succeed.
func (b *Board) Leave(ws int64) bool {
	return b.ask(ws, func(e *entry) bool {
		e.left = !e.cancelled
		return e.left
	})
}

// Count sets ws's counts: done is never shown over total once total is known (a file that grew meanwhile).
func (b *Board) Count(ws int64, done, total int64) {
	b.set(ws, done, total, nil)
}

// Waiting sets ws's counts in stage Wait with the names of the agents still in a turn.
func (b *Board) Waiting(ws int64, done, total int64, names []string) {
	b.set(ws, done, total, names)
}

func (b *Board) set(ws int64, done, total int64, names []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.m[ws]
	if e == nil {
		return
	}
	if total > 0 && done > total {
		done = total
	}
	if done < 0 {
		done = 0
	}
	if done == e.Done && total == e.Total && slices.Equal(names, e.Waiting) {
		return
	}
	e.Done, e.Total, e.Waiting = done, total, names
	e.dirty = true
	b.settle(e)
}

// settle moves the generation for e's changed counts once Spacing has passed since it last moved.
func (b *Board) settle(e *entry) {
	if now := b.now(); e.dirty && now.Sub(e.bumped) >= Spacing {
		e.bumped, e.dirty = now, false
		b.gen++
	}
}

// Get is ws's move, false when none is under way.
func (b *Board) Get(ws int64) (View, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.m[ws]
	if e == nil {
		return View{}, false
	}
	v := e.View
	v.Waiting = slices.Clone(v.Waiting)
	return v, true
}

// Generation moves when what Get says has changed enough to tell a client: a stage at once, a count once Spacing has passed, so the last
// count of a stage that then stalls is told too, by whoever asks again.
func (b *Board) Generation() int64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.m {
		b.settle(e)
	}
	return b.gen
}
