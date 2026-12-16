package daemon

import (
	"context"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/macask"
	"github.com/handline/handline/go/kit/joined"
)

// macAsks follows the macOS permission windows raised on this machine until the daemon stops, and keeps each row on the board.
func (d *Daemon) macAsks() {
	defer d.wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-d.stop; cancel() }()
	var calls func(string) *turns.Doing
	if d.cfg.Turns != nil {
		calls = d.cfg.Turns.Call
	}
	node := joined.NodeIDOf(d.cfg.Home)
	tell := func(r macask.Row) error { return dbpkg.KeepMacAsk(d.db, r.Kept(node)) }
	macask.Local(d.cfg.Home, calls, tell, d.cfg.Log).Run(ctx)
}
