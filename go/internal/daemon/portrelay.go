package daemon

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/protocol/rpc"
)

// portBackWait is how long a viewer of a runner's server waits for that runner to dial back.
const portBackWait = 10 * time.Second

// portBacks is the relays waiting for their runner's back-dial, by id.
type portBacks struct {
	mu   sync.Mutex
	by   map[string]*portBack
	wait time.Duration // 0 is portBackWait
}

// portBack is one relay waiting: the runner it asked, and the back-dial's WebSocket once it is upgraded (nil when that failed). done is
// closed when the relay ends, which lets the back-dial's handler return.
type portBack struct {
	node string
	got  chan *websocket.Conn
	done chan struct{}
}

func (b *portBacks) add(node string) (string, *portBack) {
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	id := hex.EncodeToString(raw[:])
	w := &portBack{node: node, got: make(chan *websocket.Conn, 1), done: make(chan struct{})}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.by == nil {
		b.by = map[string]*portBack{}
	}
	b.by[id] = w
	return id, w
}

// claim takes the relay waiting on id for node's back-dial; found is whether one waits on id at all.
func (b *portBacks) claim(id, node string) (w *portBack, found bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	w, found = b.by[id]
	if !found || w.node != node {
		return nil, found
	}
	delete(b.by, id)
	return w, true
}

// drop stops waiting on id; false when a back-dial claimed it first, which then delivers.
func (b *portBacks) drop(id string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.by[id]
	delete(b.by, id)
	return ok
}

// giveUp stops waiting on id; a back-dial that claimed it first is closed once delivered. true when none had.
func (b *portBacks) giveUp(id string, w *portBack) bool {
	if b.drop(id) {
		return true
	}
	if ws := <-w.got; ws != nil {
		ws.Close()
	}
	close(w.done)
	return false
}

func (b *portBacks) waitFor() time.Duration {
	if b.wait > 0 {
		return b.wait
	}
	return portBackWait
}

// relayPort opens port on runner node for the viewer: the runner is asked (runner.port.open) to dial its agent's server and dial back
// with its id, and the two WebSockets are joined. A viewer who is no owner ("" is one) opens only a server the runner's heartbeat
// lists for an agent whose session is theirs: the runner picks among the servers on a port, so every agent it lists there must be.
func (n *netDoors) relayPort(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request, token, viewer, node string, port int) {
	name, ok := n.d.machineName(node)
	if !ok {
		http.Error(w, fmt.Sprintf("refused: machine %q is not in this cluster", node), http.StatusNotFound)
		return
	}
	if !n.d.nodes.IsLinked(node) {
		http.Error(w, name+" is offline", http.StatusServiceUnavailable)
		return
	}
	if !n.d.nodes.Direct(node) && !n.d.relayPagesAvailable() {
		http.Error(w, rpc.SameNetworkOnly, http.StatusForbidden)
		return
	}
	if viewer != "" {
		agents := n.d.nodes.ServerAgents(node, port)
		if len(agents) == 0 {
			http.Error(w, fmt.Sprintf("refused: no agent's server listens on port %d on %s", port, name), http.StatusNotFound)
			return
		}
		if slices.ContainsFunc(agents, func(agent string) bool { return !n.d.seesServer(viewer, agent) }) {
			http.Error(w, fmt.Sprintf(othersServer, port), http.StatusForbidden)
			return
		}
	}
	backs := &n.d.backs
	id, wait := backs.add(node)
	if _, err := n.d.nodes.Call(node, "runner.port.open", map[string]any{"id": id, "port": port, "machine": name}); err != nil {
		backs.giveUp(id, wait)
		status, says := runnerRefusal(err)
		http.Error(w, says, status)
		return
	}
	timer := time.NewTimer(backs.waitFor())
	defer timer.Stop()
	var back *websocket.Conn
	select {
	case back = <-wait.got:
	case <-r.Context().Done():
		backs.giveUp(id, wait)
		return
	case <-timer.C:
		if backs.giveUp(id, wait) {
			http.Error(w, fmt.Sprintf("refused: %s did not dial back within %s", name, backs.waitFor()), http.StatusGatewayTimeout)
		}
		return
	}
	defer close(wait.done)
	if back == nil {
		http.Error(w, name+"'s back-dial failed", http.StatusBadGateway)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		back.Close()
		return
	}
	closeBoth := portpipe.Closer(ws, back)
	defer closeBoth()
	if leave, ok := n.holdPort(l, r.Context(), ws, token, closeBoth); ok {
		defer leave()
		portpipe.Join(ws, back, closeBoth, n.d.traffic.Pipe(n.d.portDevice(token)), n.d.traffic.Pipe(traffic.Computer))
	}
}

// backPort is a runner's back-dial for the relay waiting on id: only that runner's own device token takes it.
func (n *netDoors) backPort(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request, token, id string) {
	dev, _ := n.d.dev.ByToken(token)
	wait, found := n.d.backs.claim(id, dev.Node)
	switch {
	case !found:
		http.Error(w, "refused: no relay waits for this back-dial", http.StatusNotFound)
		return
	case wait == nil:
		http.Error(w, "refused: the token is not the runner's this relay asked", http.StatusForbidden)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		wait.got <- nil
		return
	}
	closeWS := portpipe.Closer(ws)
	leave, ok := n.holdPort(l, r.Context(), ws, token, closeWS)
	if !ok {
		closeWS()
		wait.got <- nil
		return
	}
	defer leave()
	wait.got <- ws
	<-wait.done
}

// machineName is the name of the machine node of this cluster; false when none is.
func (d *Daemon) machineName(node string) (string, bool) {
	if node == "" || d.dev == nil {
		return "", false
	}
	all, err := d.dev.Devices()
	if err != nil {
		return "", false
	}
	for _, dev := range all {
		if dev.Node == node {
			return dev.Name, true
		}
	}
	return "", false
}

// runnerRefusal is the HTTP status and line of a runner's refusal of runner.port.open.
func runnerRefusal(err error) (int, string) {
	var e *rpc.Error
	if !errors.As(err, &e) {
		return http.StatusBadGateway, err.Error()
	}
	switch e.Code {
	case "not_found":
		return http.StatusNotFound, e.Message
	case "refused":
		return http.StatusConflict, e.Message
	case "bad_request":
		return http.StatusBadRequest, e.Message
	}
	return http.StatusBadGateway, e.Message
}
