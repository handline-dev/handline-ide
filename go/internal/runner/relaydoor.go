package runner

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// The relay door: this machine has one place on the relay, which the runner's link holds, so the app here reaches the master over the
// relay through the runner (docs/relay.md, Between devices), or on the direct path the runner found through it.

// DirectFirst is how long after a direct link ended only the direct door is dialled: a master that restarts is met again there.
const DirectFirst = 10 * time.Second

// AskDirectEvery is how often a runner linked over the relay asks whether the master answers at a direct door.
const AskDirectEvery = time.Minute

// relayDecisionWait fits the first runner retry and its account-server check
// inside the app's reconnect attempt.
const relayDecisionWait = 7 * time.Second

// openRelayDoor listens on loopback at the port of Listen; with no port, or one that cannot be bound, the runner has no relay door.
func (r *Runner) openRelayDoor() {
	_, port, err := net.SplitHostPort(r.cfg.Listen)
	if err != nil || port == "" || port == "0" {
		return
	}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		r.cfg.Log("runner: the main computer is not reached over the relay by this machine's app: %v", err)
		return
	}
	r.relayLn = ln
	r.wg.Add(1)
	go r.acceptRelay(ln)
}

func (r *Runner) acceptRelay(ln net.Listener) {
	defer r.wg.Done()
	for {
		c, err := ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // out of file descriptors: the door opens again once some are free
			r.cfg.Log("runner: the relay door: %v", err)
			select {
			case <-r.stop:
				return
			case <-time.After(time.Second):
			}
			continue
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.serveRelayConn(c)
		}()
	}
}

func (r *Runner) serveRelayConn(conn net.Conn) {
	defer conn.Close()
	dial, ready := r.doorNow()
	if dial == nil && ready != nil {
		select {
		case <-ready:
			dial, ready = r.doorNow()
		case <-r.stop:
			return
		case <-time.After(relayDecisionWait):
		}
	}
	if r.removed.Load() {
		r.refuseRemovedDoor(conn)
	} else if dial != nil {
		r.pipe(conn, dial, ready)
	} else {
		r.serveOffline(conn) // no way to the master: the app is answered from this machine's own copy, or told it is offline
	}
}

// doorNow dials a stream over the runner's live direct path or relay route.
// For a relayed page it gives the signal for the next link decision, including
// while the runner reconnects.
func (r *Runner) doorNow() (func(context.Context) (net.Conn, error), <-chan struct{}) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.removed.Load() {
		return nil, nil
	}
	if p := r.onPath; p != nil {
		return p.Open, nil
	}
	if r.lastRelayed && r.linkReady == nil {
		r.linkReady = make(chan struct{})
	}
	if !r.relayed {
		if r.lastRelayed {
			return nil, r.linkReady
		}
		return nil, nil
	}
	d, err := hlclient.RelayDialer(r.cfg.Home)
	if err != nil {
		r.cfg.Log("runner: the relay door: %v", err)
		return nil, nil
	}
	token := r.cfg.Master.Token
	return func(ctx context.Context) (net.Conn, error) {
		conn, err := d.DialContext(ctx, "tcp", "master")
		if rpc.IsUnpaired(err) {
			if kept, ok := joined.Of(r.cfg.Home); ok && kept.Token != token {
				return nil, errors.New("the runner's pairing changed")
			}
		}
		return conn, err
	}, r.linkReady
}

// pipe carries c's bytes to a new stream dial makes and back until either ends or the runner stops.
func (r *Runner) pipe(c net.Conn, dial func(context.Context) (net.Conn, error), ready <-chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), hlclient.RelayWait)
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	up, err := dial(ctx)
	cancel()
	if err != nil {
		if r.removed.Load() || rpc.IsUnpaired(err) {
			r.refuseRemovedDoor(c)
			return
		}
		r.cfg.Log("runner: the relay door: %v", err)
		r.serveOffline(c)
		return
	}
	defer up.Close()
	pageEnded, masterEnded := make(chan struct{}), make(chan struct{})
	carry := func(to, from net.Conn, ended chan struct{}) {
		_, _ = io.Copy(to, from) // however it ends, both ends close
		close(ended)
	}
	go carry(up, c, pageEnded)
	go carry(c, up, masterEnded)
	select {
	case <-masterEnded:
		if ready != nil {
			// Let the runner decide whether it was removed before the page
			// reconnects. An ordinary outage still closes the page shortly.
			select {
			case <-ready:
			case <-pageEnded:
			case <-r.stop:
			case <-time.After(relayDecisionWait):
			}
		}
	case <-pageEnded:
	case <-r.stop:
	}
}

// directFirst is whether a direct link ended so lately that the relay is not dialled yet.
func (r *Runner) directFirst() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Now().Before(r.directUntil)
}

// leaveRelay ends l, a link over the relay, once the master answers at a direct door or a direct path is found, until over closes.
func (r *Runner) leaveRelay(l *rpc.Link, over <-chan struct{}) {
	t := time.NewTicker(r.cfg.Waits.AskDirect)
	defer t.Stop()
	for {
		select {
		case <-over:
			return
		case <-t.C:
		}
		m := r.master()
		if r.masterAnswers(append(r.otherDoors(), hlclient.Door{Node: m.Node, Addr: m.Addr, FP: m.Fingerprint, Signer: m.Signer}), over) || r.openPath(m.Token) != nil {
			select {
			case <-over: // the link ended while the path was looked for: the next one finds the path
			default:
				r.endLink(l)
			}
		}
	}
}

// endLink ends l, to be dialled again; not while the master hands over on it, which would read as the master gone.
func (r *Runner) endLink(l *rpc.Link) {
	if !r.promoting.Load() {
		l.Close()
	}
}
