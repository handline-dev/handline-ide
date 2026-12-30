package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
)

// The handover: a master gives its place to a runner that asks for it.

// successor is a runner a handover was answered: took gets its word that it is the main computer.
type successor struct {
	node string
	took chan struct{}
}

// handover is node.handover: this master holds its writes, stops its work, syncs its last change into the copy and waits until the
// calling runner holds it; it answers the number the runner takes and the approvals of shared devices, and joins it as a runner once
// the runner says it took over.
func (d *Daemon) handover(c *rpc.Conn, params map[string]any) (any, error) {
	node := d.nodes.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.handover is a runner's own call, on its link", "node", "")
	}
	if c.Door == rpc.RelayDoor { // the board's copy is not sent over the relay, so its last changes would never arrive
		return nil, rpc.Refused("the main computer hands over only on a direct link: the board's copy is not sent over the relay", "relay", "")
	}
	own, addr, fp, signer, err := d.canHandOver(node)
	if err != nil {
		return nil, err
	}
	if !d.master.moving.CompareAndSwap(false, true) {
		return nil, rpc.Refused("the main computer is already moving to another machine", "master", "")
	}
	number := d.number() + 1
	ctx, cancel := context.WithTimeout(context.Background(), runner.HandoverWait)
	defer cancel()
	go func() { // the runner hanging up ends the wait
		select {
		case <-c.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	d.master.hold("the main computer is moving to another machine")
	// A write let in before the hold commits before the board is synced, so none is answered here and missing there.
	err = d.master.writes.Drain(ctx)
	if err != nil {
		err = fmt.Errorf("the writes under way did not finish in time: %w", err)
	}
	d.stopWork()
	var txid uint64
	if err == nil {
		txid, err = d.copier.Synced(ctx)
	}
	if err == nil && !d.nodes.Copy.WaitHolds(node, txid, ctx.Done()) {
		err = errors.New("that machine did not take the board's last changes in time")
	}
	if err != nil {
		d.cfg.Log("master: the move to %s did not finish, so this main computer starts again: %v", node, err)
		d.master.startAgain() // the work stopped does not resume in place
		return nil, rpc.Refused("the main computer did not hand over: "+err.Error(), "copy", "")
	}
	m := joined.Master{Addrs: []string{addr}, Fingerprint: fp, Signer: signer, Token: own.Token, Device: own.Device, At: time.Now().Unix(), Node: node,
		Number: number}
	if confirms, _ := params["confirms"].(bool); confirms {
		next := &successor{node: node, took: make(chan struct{}, 1)}
		d.master.awaited.Store(next) // before the answer, which the runner's word follows
		c.AfterReply(func() {
			d.wg.Add(1)
			go d.stepDown(next, m, c.Done())
		})
	} else { // a runner that sends no word: the answer leaving is all there is to go by
		c.AfterReply(func() { d.becomeRunner(m) })
	}
	// The runner is gone and may or may not have taken over, as when this machine slept through its wait: the start check finds out.
	c.IfUnsent(d.master.startAgain)
	d.cfg.Log("master: handing over to %s as the main computer, number %d", node, number)
	// Read once no write is under way, so an approval the runner's last heartbeat came before goes with the board.
	return map[string]any{"number": number, "share_approvals": owners.Shares(protected.New(d.cfg.Home))}, nil
}

// stepDown joins m as a runner once next says it took over. Its link ending without that, or no word in time, starts this master
// again: the start check joins next if it leads after all.
func (d *Daemon) stepDown(next *successor, m joined.Master, gone <-chan struct{}) {
	defer d.wg.Done()
	select {
	case <-next.took:
		d.becomeRunner(m)
		return
	case <-gone:
	case <-time.After(2 * runner.HandoverWait):
	case <-d.stop:
		return
	}
	select {
	case <-next.took: // said just before its link ended
		d.becomeRunner(m)
	default:
		d.cfg.Log("master: %s did not say it took over, so this main computer starts again", next.node)
		d.master.startAgain()
	}
}

// tookOver is node.took_over: the runner this master handed over to is the main computer now.
func (d *Daemon) tookOver(c *rpc.Conn, _ map[string]any) (any, error) {
	next := d.master.awaited.Load()
	if next == nil || d.nodes.NodeOf(c.Root()) != next.node {
		return nil, rpc.Refused("this main computer handed over to no machine on this link", "node", "")
	}
	select {
	case next.took <- struct{}{}:
	default:
	}
	return map[string]any{}, nil
}
