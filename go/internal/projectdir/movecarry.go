package projectdir

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/protocol/rpc"
)

// How long the master waits on each step of a move's copy: the plan reads git in every worktree, and the last step checks out each
// worktree's files again.
const (
	PackWait     = 5 * time.Minute
	PieceWait    = 2 * time.Minute
	UnpackedWait = 30 * time.Minute
	abortWait    = 30 * time.Second
)

// Carry copies folders from one machine to the other at the same paths, as a move does: each folder whose repository has a remote the
// target can clone is cloned there, and only what that remote lacks goes over; each other folder goes whole but for its ignored folders
// over IgnoredFolderLimit. Each piece of from's stream goes on to to as it comes. A failure gives both sides up, which leaves nothing on
// to, and says why; done, it answers what was carried.
func Carry(from, to Remote, folders []string) (Manifest, error) {
	return CarryWatched(from, to, folders, nil)
}

// StageError is a Carry's failure at a stage of the move (movestate.Clone, Send or Place).
type StageError struct {
	Stage string
	Err   error
}

func (e *StageError) Error() string { return e.Err.Error() }
func (e *StageError) Unwrap() error { return e.Err }

// ErrCancelled is why a Carry stopped when its Watch said the move was cancelled.
var ErrCancelled = errors.New("the move was cancelled")

func at(stage string, err error) error { return &StageError{Stage: stage, Err: err} }

// Watch is told how a Carry goes; each call is optional.
type Watch struct {
	// Cloning is called once before the first clone, when there is one: total is the folders it clones.
	Cloning func(total int)
	// Cloned is called with the folders tried so far, after each.
	Cloned func(done int)
	// Packing is called when the source starts to prepare what it sends, before its size is known.
	Packing func()
	// Copying is called once the source has packed: total is the bytes its stream holds, 0 from a source that does not say.
	Copying func(total int64)
	// Carried is called with the bytes carried so far, after each piece.
	Carried func(done int64)
	// Made is called with the paths the target has made, or may have made, at its own machine: each clone as it is made, and the
	// folders and worktrees it is about to put in place; so whoever keeps a move's record can take them away if the move ends.
	Made func(paths []string)
	// Placing is called when the target starts putting the copy in place: total is the worktrees it makes again.
	Placing func(total int)
	// Cancelled is asked between the steps of a Carry and before each piece, and every PlaceEvery while the target puts the copy in
	// place; once it says true the Carry gives both sides up and answers ErrCancelled.
	Cancelled func() bool
	// Settle is how long a Carry waits for a target that was asked to give up its placing to say it has ended, before it leaves
	// what is there alone; 0 is SettleWait.
	Settle time.Duration
	// Placed is called with the worktrees made so far, about once a second while the target puts the copy in place.
	Placed func(done int)
}

// SettleWait is how long the master waits for a placing it asked to stop: one worktree's checkout may still be running.
const SettleWait = checkoutLimit + time.Minute

// PlaceEvery is how often a Carry asks the target how far it has put the copy in place.
const PlaceEvery = time.Second

// CloneWait is how long a Carry waits on one clone on the target: the clone's own limit and the call's way there and back.
const CloneWait = CloneLimit + 30*time.Second

// CarryWatched is Carry telling w (nil for none) of its steps.
func CarryWatched(from, to Remote, folders []string, w *Watch) (m Manifest, err error) {
	if w == nil {
		w = &Watch{}
	}
	id := NewID()
	stopped := func() bool { return w.Cancelled != nil && w.Cancelled() }
	if stopped() {
		return m, at(movestate.Clone, ErrCancelled)
	}
	planned, err := from.Project("plan", map[string]any{"folders": folders}, PackWait)
	if err != nil {
		return m, fmt.Errorf("%s could not pack it: %w", from.Name(), err)
	}
	if err := decode(planned["manifest"], &m); err != nil || len(m.Folders) == 0 {
		return m, fmt.Errorf("%s answered no manifest", from.Name())
	}
	if err := m.checkAsked(folders, nil); err != nil {
		return m, fmt.Errorf("%s answered a manifest that is not this move's: %w", from.Name(), err)
	}
	cloned, err := cloneEach(to, m, w, stopped)
	defer func() {
		if err != nil && len(cloned) > 0 { // what the move cloned is of no use where the project did not come
			_, _ = to.Project("remove", map[string]any{"paths": cloned}, PieceWait)
		}
	}()
	if err != nil {
		return m, err
	}
	if stopped() {
		return m, at(movestate.Clone, ErrCancelled)
	}
	pack := map[string]any{"id": id, "folders": folders}
	if len(cloned) > 0 {
		have, err := haveOn(to, cloned)
		if err != nil {
			return m, at(movestate.Clone, err)
		}
		pack["cloned"], pack["have"] = cloned, have
	}
	if w.Packing != nil {
		w.Packing()
	}
	got, err := from.Project("pack", pack, PackWait)
	if err != nil {
		return m, at(movestate.Send, fmt.Errorf("%s could not pack it: %w", from.Name(), err))
	}
	m = Manifest{} // read whole: nothing of the plan's stays where this one leaves a field out
	if err := decode(got["manifest"], &m); err != nil || len(m.Folders) == 0 {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, at(movestate.Send, fmt.Errorf("%s answered no manifest", from.Name()))
	}
	if err := m.checkAsked(folders, cloned); err != nil {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, at(movestate.Send, fmt.Errorf("%s answered a manifest that is not this move's: %w", from.Name(), err))
	}
	total := countOf(got["bytes"])
	if w.Copying != nil {
		w.Copying(total)
	}
	var carried int64
	// The target is given the manifest as it was checked, never the source's own words.
	if _, err := to.Project("unpack", map[string]any{"id": id, "manifest": m}, PieceWait); err != nil {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, at(movestate.Send, fmt.Errorf("%s cannot take it: %w", to.Name(), err))
	}
	giveUp := func(stage string, err error) (Manifest, error) {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		_, _ = to.Project("abort", map[string]any{"id": id}, abortWait)
		return m, at(stage, err)
	}
	for seq := 0; ; seq++ {
		if stopped() {
			return giveUp(movestate.Send, ErrCancelled)
		}
		piece, err := from.Project("read", map[string]any{"id": id, "seq": seq}, PieceWait)
		if err != nil {
			return giveUp(movestate.Send, fmt.Errorf("reading it on %s failed: %w", from.Name(), err))
		}
		if data, _ := piece["data"].(string); data != "" {
			if _, err := to.Project("write", map[string]any{"id": id, "seq": seq, "data": data}, PieceWait); err != nil {
				return giveUp(movestate.Send, fmt.Errorf("writing it on %s failed: %w", to.Name(), err))
			}
			carried += int64(base64.StdEncoding.DecodedLen(len(data)) - strings.Count(data[max(0, len(data)-2):], "="))
			if w.Carried != nil {
				w.Carried(carried)
			}
		} else if eof, _ := piece["eof"].(bool); !eof {
			return giveUp(movestate.Send, fmt.Errorf("%s sent an empty piece", from.Name()))
		}
		if eof, _ := piece["eof"].(bool); eof {
			sum, _ := piece["sha256"].(string)
			if w.Carried != nil {
				w.Carried(max(carried, total)) // what the stream holds is all of it now
			}
			stopWatching := watchPlacing(to, id, m, w)
			_, err := to.Project("unpacked", map[string]any{"id": id, "sha256": sum}, UnpackedWait)
			stopWatching()
			if err != nil {
				err = placeFailed(to, id, m, w, err, stopped)
				return giveUp(movestate.Place, fmt.Errorf("%s could not put it in place: %w", to.Name(), err))
			}
			return m, nil
		}
	}
}

// placeFailed is why the copy was not put in place: the target's refusal as it was; a call it did not answer, after the placing was asked
// to stop and ended, so what it made is removed (else left for the move's record, and said); or the cancel that stopped it.
func placeFailed(to Remote, id string, m Manifest, w *Watch, err error, stopped func() bool) error {
	if !IsRefusal(err) {
		if settle(to, id, w) { // it ended, and took away what it had made; what is left of the paths is of no use
			_, _ = to.Project("remove", map[string]any{"paths": m.Paths()}, PieceWait)
		} else {
			err = fmt.Errorf("%w (it did not say its placing had ended, so what it made at %s is left for the move's record to take away)", err, strings.Join(m.Paths(), ", "))
		}
	}
	if stopped() {
		return ErrCancelled
	}
	return err
}

// settle asks the target to give up the placing of move id and waits until it says none is under way: nothing is removed under a
// placing, so a path it may still make is left alone when it does not end in time. True when it ended (or never began).
func settle(to Remote, id string, w *Watch) bool {
	wait := w.Settle
	if wait == 0 {
		wait = SettleWait
	}
	deadline := time.Now().Add(wait)
	for {
		_, aborted := to.Project("abort", map[string]any{"id": id}, abortWait) // asked again each time: a lost one must not leave a late placing
		got, err := to.Project("status", map[string]any{"id": id}, PieceWait)
		if err == nil && aborted == nil {
			under, said := got["placing"].(bool) // a target that does not say cannot be taken at its word
			if !said {
				return false
			}
			if !under {
				return true
			}
		} else if err != nil && IsRefusal(err) {
			return false // a target that does not know the op cannot say
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(min(PlaceEvery, time.Until(deadline)))
	}
}

// decode reads v, as a call answered it, into out.
func decode(v any, out any) error {
	b, _ := json.Marshal(v)
	return json.Unmarshal(b, out)
}

// cloneEach clones on to each folder of m that has a remote, at its path, and answers those it cloned. A clone the target refuses
// (it cannot reach the remote, or the path is taken) leaves its folder to be sent whole; one that was not answered fails the move.
func cloneEach(to Remote, m Manifest, w *Watch, stopped func() bool) (cloned []string, err error) {
	var todo []Repo
	for _, r := range m.Repos {
		if r.Origin != "" {
			todo = append(todo, r)
		}
	}
	if len(todo) == 0 {
		return nil, nil
	}
	if w.Cloning != nil {
		w.Cloning(len(todo))
	}
	for i, r := range todo {
		if stopped() {
			return cloned, at(movestate.Clone, ErrCancelled)
		}
		_, err := to.Project("clone", map[string]any{"url": r.Origin, "path": r.Folder}, CloneWait)
		switch {
		case err == nil:
			cloned = append(cloned, r.Folder)
			made(w, r.Folder)
		case !IsRefusal(err):
			cloned = append(cloned, r.Folder) // it may have been made after all: the move removes it
			made(w, r.Folder)
			return cloned, at(movestate.Clone, fmt.Errorf("the clone of %s on %s was not answered: %w", r.Folder, to.Name(), err))
		}
		if w.Cloned != nil {
			w.Cloned(i + 1)
		}
	}
	return cloned, nil
}

// haveOn is, by path, the objects the clones at paths on to hold.
func haveOn(to Remote, paths []string) (map[string][]string, error) {
	got, err := to.Project("have", map[string]any{"paths": paths}, PieceWait)
	if err != nil {
		return nil, fmt.Errorf("%s could not say what its clones hold: %w", to.Name(), err)
	}
	var have map[string][]string
	if err := decode(got["have"], &have); err != nil {
		return nil, fmt.Errorf("%s answered what its clones hold in a form not understood", to.Name())
	}
	return have, nil
}

// countOf is a count as the master's own machine answers it (an int or int64) or as a link decodes it (a json.Number); 0 when it is none.
func countOf(v any) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	}
	n, _ := rpc.AsInt(v)
	return n
}

// made tells w a path the target has made.
func made(w *Watch, path string) {
	if w.Made != nil {
		w.Made([]string{path})
	}
}

// watchPlacing tells w how far the target has put the copy in place, until the function it answers is called. A target that cannot say
// (a runner on an older Handline refuses the op) leaves the count at zero.
func watchPlacing(to Remote, id string, m Manifest, w *Watch) (stop func()) {
	if w.Made != nil {
		w.Made(m.Paths())
	}
	made := 0
	for _, wt := range m.Worktrees {
		if !wt.Inside {
			made++
		}
	}
	if w.Placing != nil {
		w.Placing(made)
	}
	if w.Placed == nil && w.Cancelled == nil {
		return func() {}
	}
	quit := make(chan struct{})
	var mu sync.Mutex
	stopped := false
	go func() {
		for {
			select {
			case <-quit:
				return
			case <-time.After(PlaceEvery):
			}
			if w.Cancelled != nil && w.Cancelled() {
				_, _ = to.Project("abort", map[string]any{"id": id}, abortWait) // it stops between two worktrees and takes away what it made
				return
			}
			if w.Placed == nil {
				continue
			}
			got, err := to.Project("status", map[string]any{"id": id}, PieceWait)
			if err != nil {
				if IsRefusal(err) {
					return // a target on an older Handline does not know the op: the count stays where it was
				}
				continue
			}
			mu.Lock()
			if !stopped {
				w.Placed(int(countOf(got["made"])))
			}
			mu.Unlock()
		}
	}()
	return func() {
		mu.Lock()
		stopped = true
		mu.Unlock()
		close(quit)
	}
}
