package daemon

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/protocol/rpc"
)

// directDoor is the master's door on the direct paths its runners on other networks found through the relay (docs/relay.md, The direct
// path). It serves what a door on the network does, its connections marked rpc.DirectDoor, so they count as on the same network.
type directDoor struct {
	l     *networkListener
	ln    *holepunch.Listener
	stop  context.Context
	end   context.CancelFunc
	mu    sync.Mutex
	paths map[string]*holepunch.Path // by device: a new path replaces its device's last
}

func (n *netDoors) openDirect() *directDoor {
	ln := holepunch.NewListener()
	l := &networkListener{ln: ln, conns: map[net.Conn]struct{}{}}
	up := websocket.Upgrader{CheckOrigin: n.pageOrigin}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", n.serveRPC(l, &up, rpc.DirectDoor))
	mux.HandleFunc("/port", func(w http.ResponseWriter, r *http.Request) { n.servePort(l, &up, w, r) })
	mux.HandleFunc("/running", func(w http.ResponseWriter, r *http.Request) { n.serveRunning(l, &up, w, r) })
	mux.HandleFunc("/webtab", func(w http.ResponseWriter, r *http.Request) { n.backWebTab(l, &up, w, r) })
	l.srv = &http.Server{Handler: mux, ReadHeaderTimeout: rpc.RecvTimeout}
	go func() { _ = l.srv.Serve(ln) }()
	stop, end := context.WithCancel(context.Background())
	return &directDoor{l: l, ln: ln, stop: stop, end: end, paths: map[string]*holepunch.Path{}}
}

// close ends every direct path and the connections on them.
func (dd *directDoor) close() {
	dd.end()
	dd.ln.Close()
	dd.l.close()
}

// serveDirect is /direct on the relay door: a joined machine's runner and this master trade their offers there, inside the relay's
// session, and find a direct path.
func (n *netDoors) serveDirect(dd *directDoor) http.HandlerFunc {
	up := websocket.Upgrader{CheckOrigin: n.pageOrigin}
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := n.deviceToken(w, r)
		if !ok {
			return
		}
		dev, ok := n.d.dev.ByToken(token)
		if !ok || dev.Node == "" {
			http.Error(w, "refused: a direct path is for a machine of the team", http.StatusForbidden)
			return
		}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		var theirs holepunch.Offer
		ws.SetReadLimit(64 << 10)
		_ = ws.SetReadDeadline(time.Now().Add(rpc.RecvTimeout))
		err = ws.ReadJSON(&theirs)
		var side *holepunch.Side
		if err == nil {
			side, err = holepunch.Gather(n.cfg.Punch)
		}
		if err == nil {
			_ = ws.SetWriteDeadline(time.Now().Add(rpc.RecvTimeout))
			if err = ws.WriteJSON(side.Offer()); err != nil {
				side.Close()
			}
		}
		ws.Close()
		if err != nil {
			n.cfg.Log("relay: no direct path to %s: %v", dev.Name, err)
			return
		}
		p, err := side.Accept(dd.stop, theirs)
		if err != nil {
			n.cfg.Log("relay: no direct path to %s: %v", dev.Name, err)
			return
		}
		release, ok := n.d.dev.Port(token, func() { p.Close() })
		if !ok {
			p.Close()
			return
		}
		dd.mu.Lock()
		old := dd.paths[dev.ID]
		dd.paths[dev.ID] = p
		dd.mu.Unlock()
		if old != nil {
			old.Close()
		}
		n.cfg.Log("relay: a direct path to %s (%s)", dev.Name, p.Kind)
		go func() {
			dd.ln.Serve(p)
			p.Close()
			release()
			dd.mu.Lock()
			if dd.paths[dev.ID] == p {
				delete(dd.paths, dev.ID)
			}
			dd.mu.Unlock()
			n.cfg.Log("relay: the direct path to %s ended", dev.Name)
		}()
	}
}
