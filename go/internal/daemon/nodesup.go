package daemon

import (
	"sync"

	"github.com/handline/handline/go/data/team"
)

// upWatch is each lent machine's Up as the nodes topic was last told it. A heartbeat writes its node row, which the watcher tells; a
// machine that goes quiet past nodes.OfflineAfter writes nothing, so only this look tells that it went down.
type upWatch struct {
	mu   sync.Mutex
	told map[string]bool // by node id; nil before the first look
}

// checkUp tells nodes.changed when a lent machine's Up is not what the nodes topic was last told, and says whether it told. A machine
// first seen is not told here: its joining wrote its row. The first look only keeps what it saw, which a client reads at its start.
func (d *Daemon) checkUp() bool {
	ids, err := team.NodesByJoin(d.db)
	if err != nil || len(ids) == 0 { // the board holds at least this machine's row: none is a failed read, which must not forget what was told
		return false
	}
	d.up.mu.Lock()
	defer d.up.mu.Unlock()
	was, now := d.up.told, map[string]bool{}
	flipped := false
	for _, id := range ids {
		now[id] = d.nodes.State(id).Up
		if before, ok := was[id]; ok && before != now[id] {
			flipped = true
		}
	}
	d.up.told = now
	if flipped {
		d.nodesChanged()
	}
	return flipped
}
