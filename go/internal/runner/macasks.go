package runner

import (
	"context"
	"errors"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/macask"
)

// macAsks follows the macOS permission windows raised here until the runner stops, and tells the master each change of a row
// (node.macos_ask); one the master did not take is told again.
func (r *Runner) macAsks() {
	defer r.wg.Done()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { <-r.stop; cancel() }()
	tell := func(row macask.Row) error {
		l := r.linked()
		if l == nil {
			return errors.New("the main computer is not reached")
		}
		_, err := l.Call("node.macos_ask", map[string]any{"row": row}, hlclient.Quick)
		var refused *hlclient.RPCError
		if errors.As(err, &refused) { // the master answered no: told again it says no again
			r.cfg.Log("macOS permission windows: the main computer did not take a row: %v", err)
			return nil
		}
		return err
	}
	macask.Local(r.cfg.Home, r.turns.Call, tell, r.cfg.Log).Run(ctx)
}
