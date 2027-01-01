package daemon

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
)

// The handover: a master gives its place to a runner that asks for it.

// successor is a runner a handover was answered: took gets its word that it is the main computer, refused is closed once it said it
// is not.
type successor struct {
	node          string
	took, refused chan struct{}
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
	if _, err := joined.Step(d.cfg.Home, joined.HandoverAsked, joined.With{Node: node}); err != nil {
		d.master.moving.Store(false)
		return nil, rpc.Refused("the main computer cannot hand over now: "+err.Error(), "master", "")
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
	if err == nil {
		_, err = joined.Step(d.cfg.Home, joined.Stopped, joined.With{})
	}
	var txid uint64
	if err == nil {
		txid, err = d.copier.Synced(ctx)
	}
	if err == nil && !d.nodes.Copy.WaitHolds(node, txid, ctx.Done()) {
		err = errors.New("that machine did not take the board's last changes in time")
	}
	if err == nil {
		_, err = joined.Step(d.cfg.Home, joined.Copied, joined.With{})
	}
	if err != nil {
		d.cfg.Log("master: the move to %s did not finish, so this main computer starts again: %v", node, err)
		select {
		case <-c.Done(): // it hung up, and may be taking over from its copy
			d.noWord()
		default:
			d.handoverFailed(node, err.Error(), time.Now().Unix())
		}
		return nil, rpc.Refused("the main computer did not hand over: "+err.Error(), "copy", "")
	}
	m := joined.Master{Addrs: []string{addr}, Fingerprint: fp, Signer: signer, Token: own.Token, Device: own.Device, At: time.Now().Unix(), Node: node,
		Number: number}
	if confirms, _ := params["confirms"].(bool); confirms {
		next := &successor{node: node, took: make(chan struct{}, 1), refused: make(chan struct{})}
		d.master.awaited.Store(next) // before the answer, which the runner's word follows
		c.AfterReply(func() {
			d.wg.Add(1)
			go d.stepDown(next, m, c.Done())
		})
	} else { // a runner that sends no word: the answer leaving is all there is to go by
		c.AfterReply(func() { d.becomeRunner(joined.TookOver, m) })
	}
	// The runner is gone and may or may not have taken over, as when this machine slept through its wait: the start check finds out.
	c.IfUnsent(d.noWord)
	d.cfg.Log("master: handing over to %s as the main computer, number %d", node, number)
	// Read once no write is under way, so an approval the runner's last heartbeat came before goes with the board.
	return map[string]any{"number": number, "share_approvals": owners.Shares(protected.New(d.cfg.Home))}, nil
}

// stepDown joins m as a runner once next says it took over. Its link ending without that, or no word in time, has this computer start
// again and check: it joins next if that one leads after all. next saying it did not take over ends the wait too (handoverRefused).
func (d *Daemon) stepDown(next *successor, m joined.Master, gone <-chan struct{}) {
	defer d.wg.Done()
	select {
	case <-next.took:
		d.becomeRunner(joined.TookOver, m)
		return
	case <-next.refused:
		return
	case <-gone:
	case <-time.After(2 * runner.HandoverWait):
	case <-d.stop:
		return
	}
	select {
	case <-next.took: // said just before its link ended
		d.becomeRunner(joined.TookOver, m)
	case <-next.refused:
	default:
		d.cfg.Log("master: %s did not say it took over, so this computer starts again and checks", next.node)
		d.noWord()
	}
}

// noWord has this computer start again with no word of how the handover ended: it takes no write until it knows.
func (d *Daemon) noWord() {
	if _, err := joined.Step(d.cfg.Home, joined.NoWord, joined.With{}); err != nil {
		d.cfg.Log("master: the handover with no word was not kept: %v", err)
	}
	d.master.startAgain()
}

// handoverFailed steps back to the main computer after node did not take over, ends the action with why, and starts again: the work
// stopped does not resume in place.
func (d *Daemon) handoverFailed(node, why string, at int64) {
	if _, err := joined.Step(d.cfg.Home, joined.Failed, joined.With{Why: why}); err != nil {
		d.cfg.Log("master: the failed handover was not kept: %v", err)
	}
	d.moveFailed(node, why, at)
	d.master.startAgain()
}

// moveFailed records that node did not take over at at, and why: the make main action it has running ends as failed, else one of its
// own, once for each time.
func (d *Daemon) moveFailed(node, why string, at int64) {
	if err := d.recordMoveFailed(node, why, at); err != nil {
		d.cfg.Log("make main: the failure of %s was not recorded: %v", node, err)
		return
	}
	d.nodesChanged()
}

func (d *Daemon) recordMoveFailed(node, why string, at int64) error {
	last, found, err := actions.LastOf(d.db, node, actions.KindMakeMain)
	if err != nil {
		return err
	}
	if told, _ := last.Facts["failed_at"].(float64); found && int64(told) == at {
		return nil
	}
	now := time.Now().Unix()
	row, _, err := actions.Begin(d.db, actions.KindMakeMain, node, fmt.Sprintf("takeover-%s-%d", node, at), "taking over", map[string]any{"from": d.nodes.Self}, now)
	if err != nil && !errors.Is(err, actions.ErrRunning) {
		return err
	}
	if row.State != actions.Running {
		return nil
	}
	if row.Facts == nil {
		row.Facts = map[string]any{}
	}
	row.Facts["failed_at"] = at
	if err := actions.SetFacts(d.db, row.ID, row.Facts); err != nil {
		return err
	}
	_, err = actions.End(d.db, row.ID, actions.Failed, d.nodeLabel(node)+" could not take over as the main computer: "+why, now)
	return err
}

// tookOver is node.took_over: the runner this master handed over to is the main computer now.
func (d *Daemon) tookOver(c *rpc.Conn, _ map[string]any) (any, error) {
	next, err := d.successorOn(c)
	if err != nil {
		return nil, err
	}
	select {
	case next.took <- struct{}{}:
	default:
	}
	return map[string]any{}, nil
}

// handoverRefused is node.handover_failed: the runner this master handed over to did not take over, and says why.
func (d *Daemon) handoverRefused(c *rpc.Conn, params map[string]any) (any, error) {
	next, err := d.successorOn(c)
	if err != nil {
		return nil, err
	}
	d.master.awaited.Store(nil)
	why, _ := params["reason"].(string)
	at, _ := rpc.AsInt(params["at"])
	c.AfterReply(func() {
		d.handoverFailed(next.node, why, at)
		close(next.refused)
	})
	return map[string]any{}, nil
}

// successorOn is the runner this master waits on, when c is its link.
func (d *Daemon) successorOn(c *rpc.Conn) (*successor, error) {
	next := d.master.awaited.Load()
	if next == nil || d.nodes.NodeOf(c.Root()) != next.node {
		return nil, rpc.Refused("this main computer handed over to no machine on this link", "node", "")
	}
	return next, nil
}
