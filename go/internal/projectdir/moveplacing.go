package projectdir

import (
	"sync"
	"sync/atomic"
)

// placement is the target's putting a copy in place: how many worktrees it has made again, which the master asks of it ("status") since
// "unpacked" does not answer until all are, whether it was asked to stop ("abort"), and the paths it makes, which nothing may remove
// meanwhile.
type placement struct {
	made      atomic.Int64
	cancelled atomic.Bool
	paths     []string
}

var (
	placingMu sync.Mutex
	placing   = map[string]*placement{}
)

// startPlacing registers id's placement until the function it answers is called.
func startPlacing(id string, paths []string) (pl *placement, done func()) {
	pl = &placement{paths: paths}
	placingMu.Lock()
	placing[id] = pl
	placingMu.Unlock()
	return pl, func() {
		placingMu.Lock()
		delete(placing, id)
		placingMu.Unlock()
	}
}

func placedOf(id string) (made int64, under bool) {
	placingMu.Lock()
	defer placingMu.Unlock()
	if pl := placing[id]; pl != nil {
		return pl.made.Load(), true
	}
	return 0, false
}

// cancelPlacing asks id's placement, when one is under way, to stop between two steps and take away what it made.
func cancelPlacing(id string) {
	placingMu.Lock()
	defer placingMu.Unlock()
	if pl := placing[id]; pl != nil {
		pl.cancelled.Store(true)
	}
}

// withoutPlacing is list but the paths a placement under way makes, or lies in: a remove never takes what is being put in place.
func withoutPlacing(list []string) []string {
	placingMu.Lock()
	defer placingMu.Unlock()
	var out []string
	for _, p := range list {
		held := false
		for _, pl := range placing {
			for _, q := range pl.paths {
				held = held || Within(p, q) || Within(q, p)
			}
		}
		if !held {
			out = append(out, p)
		}
	}
	return out
}
