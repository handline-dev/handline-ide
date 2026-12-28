package runner

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/holepunch"
)

// The direct path: when the master's doors do not answer, the runner and the master trade offers over the relay and find a UDP path
// between their networks (docs/relay.md, The direct path); a link on it counts as direct. A path that cannot be found is tried again
// when the relayed link asks the direct doors.

// dialOnPath is the master's /rpc on the direct path, and the path: the one up, or a new one unless the last try failed lately; a nil
// path when there is none.
func (r *Runner) dialOnPath(token string) (*websocket.Conn, *holepunch.Path) {
	r.mu.Lock()
	p := r.path
	lately := time.Since(r.pathFailed) < r.cfg.Waits.AskDirect
	r.mu.Unlock()
	if p == nil || gone(p) {
		if lately {
			return nil, nil
		}
		if p = r.openPath(token); p == nil {
			return nil, nil
		}
	}
	ws, err := hlclient.DialPath(p, "/rpc", nil)
	if err != nil {
		r.cfg.Log("runner: the direct path: %v", err)
		r.dropPath(p)
		return nil, nil
	}
	return ws, p
}

func gone(p *holepunch.Path) bool {
	select {
	case <-p.Done():
		return true
	default:
		return false
	}
}

// openPath finds a direct path to the master and keeps it, or is the one another call found meanwhile; nil when none was found, which
// it logs when the reason is new. One runs at a time: two would each replace the other's path at both ends.
func (r *Runner) openPath(token string) *holepunch.Path {
	r.opening.Lock()
	defer r.opening.Unlock()
	r.mu.Lock()
	if p := r.path; p != nil && !gone(p) {
		r.mu.Unlock()
		return p
	}
	r.mu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	p, err := hlclient.OpenPath(ctx, r.cfg.Home, token, r.cfg.Punch)
	r.mu.Lock()
	if err != nil {
		r.pathFailed = time.Now()
		said := r.pathSaid
		r.pathSaid = err.Error()
		r.mu.Unlock()
		if err.Error() != said && !errors.Is(err, hlclient.ErrNoRelay) {
			r.cfg.Log("runner: %v", err)
		}
		return nil
	}
	if r.stopped {
		r.mu.Unlock()
		p.Close()
		return nil
	}
	old := r.path
	r.path, r.pathSaid = p, ""
	r.mu.Unlock()
	if old != nil {
		old.Close()
	}
	r.cfg.Log("runner: a direct path to the main computer (%s)", p.Kind)
	return p
}

// dropPath ends p, the direct path, once the master answers at a door or p carries no link; nil is the one kept, whichever it is.
func (r *Runner) dropPath(p *holepunch.Path) {
	r.mu.Lock()
	if p == nil {
		p = r.path
	}
	if r.path == p {
		r.path = nil
	}
	r.mu.Unlock()
	if p != nil {
		p.Close()
	}
}

// dialDoor opens path on the master's door with header: on the direct path while the link is on one, then the relay or the master's address.
// The back-dial follows the current runner link.
func (r *Runner) dialDoor(path string, header http.Header) (*websocket.Conn, error) {
	r.mu.Lock()
	p, relayed := r.onPath, r.relayed
	r.mu.Unlock()
	return r.dialDoorOn(p, relayed, path, header)
}

func (r *Runner) dialDoorOn(p *holepunch.Path, relayed bool, path string, header http.Header) (*websocket.Conn, error) {
	if p != nil {
		return hlclient.DialPath(p, path, header)
	}
	if relayed {
		return hlclient.DialRelayDoor(r.cfg.Home, path, header)
	}
	m := r.master()
	return hlclient.DialAnyWithin(hlclient.DoorWait, m.Addrs, m.Fingerprint, m.Signer, path, header)
}
