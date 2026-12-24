package projectdir

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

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

// Carry copies folders from one machine to the other at the same paths, as a move does: each piece of from's stream goes on to to as it
// comes. A failure gives both sides up, which leaves nothing on to, and says why; done, it answers what was carried.
func Carry(from, to Remote, folders []string) (Manifest, error) {
	return CarryWatched(from, to, folders, nil)
}

// Watch is told how a Carry goes; each call is optional.
type Watch struct {
	// Copying is called once the source has packed: total is the bytes its stream holds, 0 from a source that does not say.
	Copying func(total int64)
	// Carried is called with the bytes carried so far, after each piece.
	Carried func(done int64)
	// Placing is called when the target starts putting the copy in place: total is the worktrees it makes again.
	Placing func(total int)
	// Placed is called with the worktrees made so far, about once a second while the target puts the copy in place.
	Placed func(done int)
}

// PlaceEvery is how often a Carry asks the target how far it has put the copy in place.
const PlaceEvery = time.Second

// CarryWatched is Carry telling w (nil for none) of its steps.
func CarryWatched(from, to Remote, folders []string, w *Watch) (Manifest, error) {
	if w == nil {
		w = &Watch{}
	}
	id := NewID()
	var m Manifest
	got, err := from.Project("pack", map[string]any{"id": id, "folders": folders}, PackWait)
	if err != nil {
		return m, fmt.Errorf("%s could not pack it: %w", from.Name(), err)
	}
	b, _ := json.Marshal(got["manifest"])
	if err := json.Unmarshal(b, &m); err != nil || len(m.Folders) == 0 {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, fmt.Errorf("%s answered no manifest", from.Name())
	}
	total := countOf(got["bytes"])
	if w.Copying != nil {
		w.Copying(total)
	}
	var carried int64
	if _, err := to.Project("unpack", map[string]any{"id": id, "manifest": got["manifest"]}, PieceWait); err != nil {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, fmt.Errorf("%s cannot take it: %w", to.Name(), err)
	}
	giveUp := func(err error) (Manifest, error) {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		_, _ = to.Project("abort", map[string]any{"id": id}, abortWait)
		return m, err
	}
	for seq := 0; ; seq++ {
		piece, err := from.Project("read", map[string]any{"id": id, "seq": seq}, PieceWait)
		if err != nil {
			return giveUp(fmt.Errorf("reading it on %s failed: %w", from.Name(), err))
		}
		if data, _ := piece["data"].(string); data != "" {
			if _, err := to.Project("write", map[string]any{"id": id, "seq": seq, "data": data}, PieceWait); err != nil {
				return giveUp(fmt.Errorf("writing it on %s failed: %w", to.Name(), err))
			}
			carried += int64(base64.StdEncoding.DecodedLen(len(data)) - strings.Count(data[max(0, len(data)-2):], "="))
			if w.Carried != nil {
				w.Carried(carried)
			}
		} else if eof, _ := piece["eof"].(bool); !eof {
			return giveUp(fmt.Errorf("%s sent an empty piece", from.Name()))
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
				if !IsRefusal(err) { // unanswered: it may have put the copy in place after all, which the project does not use
					_, _ = to.Project("remove", map[string]any{"paths": m.Paths()}, PieceWait)
				}
				return giveUp(fmt.Errorf("%s could not put it in place: %w", to.Name(), err))
			}
			return m, nil
		}
	}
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

// watchPlacing tells w how far the target has put the copy in place, until the function it answers is called. A target that cannot say
// (a runner on an older Handline refuses the op) leaves the count at zero.
func watchPlacing(to Remote, id string, m Manifest, w *Watch) (stop func()) {
	made := 0
	for _, wt := range m.Worktrees {
		if !wt.Inside {
			made++
		}
	}
	if w.Placing != nil {
		w.Placing(made)
	}
	if w.Placed == nil {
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
