package runner

import (
	"context"
	"errors"
	"io"
	"net"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/protocol/rpc"
)

// The relay door: this machine has one place on the relay, which the runner's link holds, so the app here reaches the master over the
// relay through the runner (docs/relay.md, Between devices), or on the direct path the runner found through it.

// DirectFirst is how long after a direct link ended only the direct door is dialled: a master that restarts is met again there.
const DirectFirst = 10 * time.Second

// AskDirectEvery is how often a runner linked over the relay asks whether the master answers at a direct door.
const AskDirectEvery = time.Minute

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
		d := r.doorNow()
		if d == nil {
			c.Close()
			continue
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.pipe(c, d)
		}()
	}
}

// doorNow dials a stream to the master over what the runner's link runs on now, the relay or a direct path; nil while the link is on
// a door of the master's or down. It is taken while the link is there, so once the link goes to a door it dials no more.
func (r *Runner) doorNow() func(ctx context.Context) (net.Conn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.onPath; p != nil {
		return p.Open
	}
	if !r.relayed {
		return nil
	}
	d, err := hlclient.RelayDialer(r.cfg.Home)
	if err != nil {
		r.cfg.Log("runner: the relay door: %v", err)
		return nil
	}
	return func(ctx context.Context) (net.Conn, error) { return d.DialContext(ctx, "tcp", "master") }
}

// pipe carries c's bytes to a new stream dial makes and back until either ends or the runner stops.
func (r *Runner) pipe(c net.Conn, dial func(ctx context.Context) (net.Conn, error)) {
	defer c.Close()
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
		r.cfg.Log("runner: the relay door: %v", err)
		return
	}
	defer up.Close()
	ended := make(chan struct{}, 2)
	carry := func(to, from net.Conn) {
		_, _ = io.Copy(to, from) // however it ends, both ends close
		ended <- struct{}{}
	}
	go carry(up, c)
	go carry(c, up)
	select {
	case <-ended:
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
		if r.masterAnswers(append(r.otherDoors(), hlclient.Door{Node: m.Node, Addr: m.Addr, FP: m.Fingerprint}), over) || r.openPath(m.Token) != nil {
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
